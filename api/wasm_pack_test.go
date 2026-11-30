package api_test

import (
	"archive/tar"
	"blockexchange/api"
	"blockexchange/core"
	"blockexchange/testutils"
	"blockexchange/types"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/gorilla/mux"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
)

// a file of a pack (zstd compressed tar)
func readPackFile(t *testing.T, data []byte, name string) []byte {
	zr, err := zstd.NewReader(bytes.NewReader(data))
	assert.NoError(t, err)
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		assert.NoError(t, err)
		if hdr.Name == name {
			content, err := io.ReadAll(tr)
			assert.NoError(t, err)
			return content
		}
	}
	t.Fatalf("%s not found in the pack", name)
	return nil
}

// local repository with a single commit
func createRepo(t *testing.T, dir string, files map[string]string) {
	assert.NoError(t, os.MkdirAll(dir, 0755))
	for name, content := range files {
		assert.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0644))
	}
	for _, args := range [][]string{{"init", "--quiet"}, {"add", "-A"}, {"commit", "--quiet", "-m", "x"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		out, err := cmd.CombinedOutput()
		assert.NoError(t, err, string(out))
	}
}

func TestWasmPackRoutes(t *testing.T) {
	base := t.TempDir()
	createRepo(t, filepath.Join(base, "minetest_game"), map[string]string{"game.conf": "name = x\n"})
	createRepo(t, filepath.Join(base, "promise"), map[string]string{"mod.conf": "name = promise\n"})

	old_protocols, old_builtin := core.WasmPackGitProtocols, core.WasmPackBuiltinMods
	core.WasmPackGitProtocols = "file"
	core.WasmPackBuiltinMods = []string{"file://" + filepath.Join(base, "promise")}
	t.Cleanup(func() { core.WasmPackGitProtocols, core.WasmPackBuiltinMods = old_protocols, old_builtin })

	cfg := types.CreateConfig()
	cfg.WasmPackCacheDir = t.TempDir()
	a, _, err := api.NewApi(testutils.CreateTestDatabase(t), cfg)
	assert.NoError(t, err)

	owner := testutils.CreateUser(a.UserRepo, t, nil)
	other := testutils.CreateUser(a.UserRepo, t, nil)
	schema := testutils.CreateSchema(a.SchemaRepo, t, owner, nil)

	// one token per user: the config pack (and its etag) contains the token, a new jwt per request
	// would change the etag whenever the expiry (second resolution) differs
	tokens := map[string]string{}
	// user nil: anonymous
	call := func(handler api.SecureHandler, user *types.User, if_none_match string) *httptest.ResponseRecorder {
		r := mux.SetURLVars(httptest.NewRequest("GET", "http://", nil), map[string]string{"schema_uid": schema.UID})
		if if_none_match != "" {
			r.Header.Set("If-None-Match", if_none_match)
		}
		w := httptest.NewRecorder()
		if user != nil {
			if tokens[user.UID] == "" {
				loginWith(t, r, user)
				tokens[user.UID] = r.Header.Get("Authorization")
			}
			r.Header.Set("Authorization", tokens[user.UID])
		}
		a.OptionalSecure(handler)(w, r)
		return w
	}
	handlers := []api.SecureHandler{a.GetWasmPack, a.GetWasmBuiltinPack, a.GetWasmConfigPack}

	// no dependencies yet: nothing to edit, not playable
	for _, handler := range handlers {
		assert.Equal(t, 404, call(handler, owner, "").Code)
		assert.Equal(t, 403, call(handler, other, "").Code)
		assert.Equal(t, 403, call(handler, nil, "").Code)
	}
	// the dependency url is validated by the api, local repositories are only possible directly in the database
	mod_dep := &types.SchemaModDependency{
		SchemaUID: schema.UID, ModType: types.SchemaModDependencyTypeMod, GitURL: "file://" + filepath.Join(base, "promise"),
	}
	assert.NoError(t, a.SchemaModDependencyRepo.Create(mod_dep))
	// mods only: still not playable
	for _, handler := range handlers {
		assert.Equal(t, 403, call(handler, other, "").Code)
		assert.Equal(t, 403, call(handler, nil, "").Code)
	}
	assert.NoError(t, a.SchemaModDependencyRepo.Delete(mod_dep.UID))
	assert.NoError(t, a.SchemaModDependencyRepo.Create(&types.SchemaModDependency{
		SchemaUID: schema.UID, ModType: types.SchemaModDependencyTypeGame, GitURL: "file://" + filepath.Join(base, "minetest_game"),
	}))

	for _, handler := range handlers {
		w := call(handler, owner, "")
		assert.Equal(t, 200, w.Code)
		assert.Equal(t, "application/zstd", w.Header().Get("Content-Type"))
		assert.Equal(t, "private, no-cache", w.Header().Get("Cache-Control"))
		etag := w.Header().Get("ETag")
		assert.NotEmpty(t, etag)
		assert.Greater(t, w.Body.Len(), 0)

		// unchanged: not modified
		w = call(handler, owner, etag)
		assert.Equal(t, 304, w.Code)
		assert.Equal(t, 0, w.Body.Len())
	}

	// "Play Online": everyone gets the packs of a schematic with a game dependency
	for _, user := range []*types.User{other, nil} {
		for _, handler := range handlers {
			w := call(handler, user, "")
			assert.Equal(t, 200, w.Code)
			assert.Greater(t, w.Body.Len(), 0)
		}
	}

	provision_of := func(user *types.User) *core.WasmProvision {
		w := call(a.GetWasmConfigPack, user, "")
		assert.Equal(t, 200, w.Code)
		p := &core.WasmProvision{}
		assert.NoError(t, json.Unmarshal(readPackFile(t, w.Body.Bytes(), core.WasmPackWorldDir+"/bx_provision.json"), p))
		return p
	}
	// the saved state of the user is restored through bx_provision.json in the config pack
	provision := func() *core.WasmProvision { return provision_of(owner) }
	p := provision()
	assert.Nil(t, p.Player)
	assert.Equal(t, tokens[owner.UID], p.Token)
	assert.True(t, p.SavePlayerState)

	// play mode: read-only, no token, nothing saved or restored (even with a saved state of the user)
	assert.NoError(t, a.SchemaWasmStateRepo.Set(&types.SchemaWasmState{SchemaUID: schema.UID, UserUID: other.UID,
		State: &types.WasmPlayerState{Inventory: map[string][]string{"main": {"default:stone 99"}}}}))
	for _, user := range []*types.User{other, nil} {
		p := provision_of(user)
		assert.Equal(t, schema.UID, p.SchemaUID)
		assert.Empty(t, p.Token)
		assert.False(t, p.SavePlayerState)
		assert.Nil(t, p.Player)
	}
	// the mod treats any token string as login, it has to be left out
	w := call(a.GetWasmConfigPack, nil, "")
	assert.NotContains(t, string(readPackFile(t, w.Body.Bytes(), core.WasmPackWorldDir+"/bx_provision.json")), `"token"`)
	// same config pack for all anonymous players
	etag := w.Header().Get("ETag")
	assert.Equal(t, 304, call(a.GetWasmConfigPack, nil, etag).Code)

	// a stale/invalid token is treated as anonymous
	r := mux.SetURLVars(httptest.NewRequest("GET", "http://", nil), map[string]string{"schema_uid": schema.UID})
	r.Header.Set("Authorization", "invalid")
	rec := httptest.NewRecorder()
	a.OptionalSecure(a.GetWasmConfigPack)(rec, r)
	assert.Equal(t, 200, rec.Code)
	assert.Equal(t, etag, rec.Header().Get("ETag"))

	// play mode starts at the start view of the 3d viewer
	camera := &types.SchemaViewCamera{Position: types.Vector3{X: 5, Y: 6, Z: 7}, Target: types.Vector3{X: 5, Y: 6, Z: 8}}
	assert.NoError(t, a.SchemaRepo.UpdateViewCamera(schema.UID, camera))
	for _, user := range []*types.User{other, nil} {
		p := provision_of(user)
		assert.Equal(t, camera.PlayerState(), p.Player)
		assert.Empty(t, p.Token)
		assert.False(t, p.SavePlayerState)
	}
	w = call(a.GetWasmConfigPack, nil, "")
	assert.Contains(t, string(readPackFile(t, w.Body.Bytes(), core.WasmPackMinetestConf)), "static_spawnpoint = (5,4.375,7)\n")
	// the camera changed: new config pack
	assert.NotEqual(t, etag, w.Header().Get("ETag"))

	// a camera outside the (resized) schema: default spawn
	assert.NoError(t, a.SchemaRepo.UpdateViewCamera(schema.UID, &types.SchemaViewCamera{
		Position: types.Vector3{X: 5000, Y: 6, Z: 7}, Target: types.Vector3{X: 5, Y: 6, Z: 8},
	}))
	assert.Nil(t, provision_of(nil).Player)

	// the owner keeps the saved state (none yet for the camera): the start view only applies to play mode
	assert.NoError(t, a.SchemaRepo.UpdateViewCamera(schema.UID, camera))
	assert.Nil(t, provision().Player)

	player := &types.WasmPlayerState{
		Position:  &types.Vector3{X: 10, Y: 2, Z: 3},
		Yaw:       1,
		Inventory: map[string][]string{"main": {"default:stone 99"}},
		WorldEdit: &types.WasmWorldEditState{Pos1: &types.Vector3{X: 1}},
		Meta:      map[string]string{"skybox:skybox": "dark"},
	}
	assert.NoError(t, a.SchemaWasmStateRepo.Set(&types.SchemaWasmState{SchemaUID: schema.UID, UserUID: owner.UID, State: player}))
	assert.Equal(t, player, provision().Player)

	// positions outside the schema (resized since): only the rest is restored
	far := &types.WasmPlayerState{
		Position:  &types.Vector3{X: 1000},
		Inventory: map[string][]string{"main": {"default:stone 99"}},
		WorldEdit: &types.WasmWorldEditState{Pos1: &types.Vector3{X: 1}},
		Meta:      map[string]string{"skybox:skybox": "dark"},
	}
	assert.NoError(t, a.SchemaWasmStateRepo.Set(&types.SchemaWasmState{SchemaUID: schema.UID, UserUID: owner.UID, State: far}))
	assert.Equal(t, &types.WasmPlayerState{Inventory: far.Inventory, Meta: far.Meta}, provision().Player)

	// unusable content: fresh start
	assert.NoError(t, a.SchemaWasmStateRepo.Set(&types.SchemaWasmState{SchemaUID: schema.UID, UserUID: owner.UID, State: &types.WasmPlayerState{Yaw: 100}}))
	assert.Nil(t, provision().Player)
}
