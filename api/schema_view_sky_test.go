package api_test

import (
	"blockexchange/core"
	"blockexchange/testutils"
	"blockexchange/types"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
)

func TestSchemaViewSky(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)
	other := testutils.CreateUser(api.UserRepo, t, nil)
	schema := testutils.CreateSchema(api.SchemaRepo, t, user, &types.Schema{
		Name:  testutils.CreateName(10),
		SizeX: 20,
		SizeY: 10,
		SizeZ: 30,
	})

	// login without the admin permission
	login := func(r *http.Request, u *types.User) {
		c := core.New(types.CreateConfig(), nil)
		token, err := c.CreateJWT(u, []types.JWTPermission{types.JWTPermissionUpload, types.JWTPermissionManagement}, time.Hour)
		assert.NoError(t, err)
		r.Header.Set("Authorization", token)
	}

	set := func(as *types.User, sky *types.SchemaViewSky) *httptest.ResponseRecorder {
		buf, _ := json.Marshal(sky)
		r := httptest.NewRequest("PUT", "http://", bytes.NewBuffer(buf))
		r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
		login(r, as)
		w := httptest.NewRecorder()
		api.Secure(api.SetSchemaViewSky)(w, r)
		return w
	}

	del := func(as *types.User) *httptest.ResponseRecorder {
		r := httptest.NewRequest("DELETE", "http://", nil)
		r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
		login(r, as)
		w := httptest.NewRecorder()
		api.Secure(api.DeleteSchemaViewSky)(w, r)
		return w
	}

	stored := func() *types.SchemaViewSky {
		s, err := api.SchemaRepo.GetSchemaByUID(schema.UID)
		assert.NoError(t, err)
		return s.ViewSky
	}

	textures := []string{"sky_top.png", "sky_bottom.png", "sky_east.png", "sky_west.png", "sky_south.png", "sky_north.png^[colorize:#ff0000:50"}
	preset := &types.Skybox{Name: testutils.CreateName(10), BaseColor: "#bccad8", Textures: textures}
	assert.NoError(t, api.SkyboxRepo.Create(preset))

	stored_skybox := &types.SchemaViewSky{Type: "skybox", SkyboxUID: preset.UID}
	resolved := &types.SchemaViewSky{Type: "skybox", SkyboxUID: preset.UID, BaseColor: "#bccad8", Textures: textures, Name: preset.Name}

	// owner, a base_color is ignored
	w := set(user, &types.SchemaViewSky{Type: "skybox", SkyboxUID: preset.UID, BaseColor: "#ffffff"})
	assert.Equal(t, 200, w.Result().StatusCode)
	res := &types.SchemaViewSky{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), res))
	assert.Equal(t, resolved, res)
	assert.Equal(t, stored_skybox, stored())

	// returned resolved by the search
	list, err := api.SchemaSearchRepo.Search(&types.SchemaSearchRequest{SchemaUID: &schema.UID})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(list))
	assert.Equal(t, resolved, list[0].Schema.ViewSky)

	// another user
	w = set(other, &types.SchemaViewSky{Type: "plain", BaseColor: "#000000"})
	assert.Equal(t, 403, w.Result().StatusCode)
	assert.Equal(t, stored_skybox, stored())

	// invalid
	for _, sky := range []*types.SchemaViewSky{
		{Type: "rainbow"},
		{Type: "plain", BaseColor: "red"},
		{Type: "plain", BaseColor: "#12345"},
		{Type: "plain", Textures: textures},
		{Type: "skybox"},
		{Type: "skybox", SkyboxUID: "not-a-uuid"},
		{Type: "skybox", SkyboxUID: "00000000-0000-0000-0000-000000000000"},
		{Type: "skybox", SkyboxUID: preset.UID, Textures: textures},
		{Type: "skybox", BaseColor: "#bccad8", Textures: textures},
	} {
		w = set(user, sky)
		assert.Equal(t, 400, w.Result().StatusCode, "sky: %+v", sky)
	}
	assert.Equal(t, stored_skybox, stored())

	// plain
	plain := &types.SchemaViewSky{Type: "plain", BaseColor: "#102030"}
	w = set(user, plain)
	assert.Equal(t, 200, w.Result().StatusCode)
	assert.Equal(t, plain, stored())

	// regular is stored as null (viewer default)
	w = set(user, &types.SchemaViewSky{Type: "regular", BaseColor: "#ffffff"})
	assert.Equal(t, 200, w.Result().StatusCode)
	assert.Equal(t, "null", strings.TrimSpace(w.Body.String()))
	assert.Nil(t, stored())

	// delete, another user
	assert.Equal(t, 200, set(user, plain).Result().StatusCode)
	assert.Equal(t, 403, del(other).Result().StatusCode)
	assert.Equal(t, plain, stored())

	// delete, owner
	assert.Equal(t, 200, del(user).Result().StatusCode)
	assert.Nil(t, stored())
}
