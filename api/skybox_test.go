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

var skyboxTextures = []string{"sky_top.png", "sky_bottom.png", "sky_east.png", "sky_west.png", "sky_south.png", "sky_north.png^[colorize:#ff0000:50"}

func TestSkyboxCRUD(t *testing.T) {
	api := NewTestApi(t)
	admin := testutils.CreateUser(api.UserRepo, t, nil)
	name := testutils.CreateName(10)

	call := func(handler func(http.ResponseWriter, *http.Request), method, uid string, body any) *httptest.ResponseRecorder {
		buf, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "http://", bytes.NewBuffer(buf))
		if uid != "" {
			r = mux.SetURLVars(r, map[string]string{"skybox_uid": uid})
		}
		Login(t, r, admin)
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}

	// create
	w := call(api.Secure(api.CreateSkybox), "POST", "", map[string]any{
		"name": " " + name + " ", "description": "desc", "base_color": "#bccad8", "textures": skyboxTextures,
	})
	assert.Equal(t, 200, w.Result().StatusCode, w.Body.String())
	k := &types.Skybox{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), k))
	assert.NotEmpty(t, k.UID)
	assert.Equal(t, name, k.Name)
	assert.Equal(t, skyboxTextures, k.Textures)
	assert.NotZero(t, k.Created)

	// listed
	r := httptest.NewRequest("GET", "http://", nil)
	w = httptest.NewRecorder()
	api.GetSkyboxes(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)
	list := []*types.Skybox{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	found := false
	for _, e := range list {
		if e.UID == k.UID {
			found = true
			assert.Equal(t, skyboxTextures, e.Textures)
		}
	}
	assert.True(t, found)

	// duplicate name
	w = call(api.Secure(api.CreateSkybox), "POST", "", map[string]any{
		"name": name, "base_color": "#bccad8", "textures": skyboxTextures,
	})
	assert.Equal(t, 409, w.Result().StatusCode)

	// validation
	for _, req := range []map[string]any{
		{"name": "  ", "base_color": "#bccad8", "textures": skyboxTextures},
		{"name": strings.Repeat("a", 129), "base_color": "#bccad8", "textures": skyboxTextures},
		{"name": "x" + name, "base_color": "red", "textures": skyboxTextures},
		{"name": "x" + name, "base_color": "", "textures": skyboxTextures},
		{"name": "x" + name, "base_color": "#bccad8", "textures": skyboxTextures[:5]},
		{"name": "x" + name, "base_color": "#bccad8", "textures": append(append([]string{}, skyboxTextures[:5]...), "")},
		{"name": "x" + name, "base_color": "#bccad8", "textures": append(append([]string{}, skyboxTextures[:5]...), strings.Repeat("a", 257))},
		{"name": "x" + name, "base_color": "#bccad8", "textures": append(append([]string{}, skyboxTextures[:5]...), "a\nb.png")},
	} {
		w = call(api.Secure(api.CreateSkybox), "POST", "", req)
		assert.Equal(t, 400, w.Result().StatusCode, "request: %+v", req)
	}

	// a schematic using the preset
	user := testutils.CreateUser(api.UserRepo, t, nil)
	schema := testutils.CreateSchema(api.SchemaRepo, t, user, &types.Schema{Name: testutils.CreateName(10), SizeX: 1, SizeY: 1, SizeZ: 1})
	assert.NoError(t, api.SchemaRepo.UpdateViewSky(schema.UID, &types.SchemaViewSky{Type: "skybox", SkyboxUID: k.UID}))

	search := func() *types.SchemaViewSky {
		res, err := api.SchemaSearchRepo.Search(&types.SchemaSearchRequest{SchemaUID: &schema.UID})
		assert.NoError(t, err)
		assert.Equal(t, 1, len(res))
		return res[0].Schema.ViewSky
	}
	assert.Equal(t, skyboxTextures, search().Textures)

	// update, changes the schematic's sky
	changed := append(append([]string{}, skyboxTextures[:5]...), "other_north.png")
	w = call(api.Secure(api.UpdateSkybox), "PUT", k.UID, map[string]any{
		"name": "renamed " + name, "description": "", "base_color": "#000000", "textures": changed,
	})
	assert.Equal(t, 200, w.Result().StatusCode, w.Body.String())
	sky := search()
	assert.Equal(t, changed, sky.Textures)
	assert.Equal(t, "#000000", sky.BaseColor)
	assert.Equal(t, "renamed "+name, sky.Name)

	// update, unknown preset
	w = call(api.Secure(api.UpdateSkybox), "PUT", "00000000-0000-0000-0000-000000000000", map[string]any{
		"name": "y" + name, "base_color": "#000000", "textures": changed,
	})
	assert.Equal(t, 404, w.Result().StatusCode)

	// delete, resets the schematic to the regular sky
	w = call(api.Secure(api.DeleteSkybox), "DELETE", k.UID, nil)
	assert.Equal(t, 200, w.Result().StatusCode)
	stored, err := api.SkyboxRepo.GetByUID(k.UID)
	assert.NoError(t, err)
	assert.Nil(t, stored)
	s, err := api.SchemaRepo.GetSchemaByUID(schema.UID)
	assert.NoError(t, err)
	assert.Nil(t, s.ViewSky)
	assert.Nil(t, search())
}

func TestSkyboxStaleReference(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)
	schema := testutils.CreateSchema(api.SchemaRepo, t, user, &types.Schema{Name: testutils.CreateName(10), SizeX: 1, SizeY: 1, SizeZ: 1})
	assert.NoError(t, api.SchemaRepo.UpdateViewSky(schema.UID, &types.SchemaViewSky{Type: "skybox", SkyboxUID: "00000000-0000-0000-0000-000000000000"}))

	res, err := api.SchemaSearchRepo.Search(&types.SchemaSearchRequest{SchemaUID: &schema.UID})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(res))
	assert.Nil(t, res[0].Schema.ViewSky)
}

func TestSkyboxRequiresAdmin(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)
	k := &types.Skybox{Name: testutils.CreateName(10), BaseColor: "#bccad8", Textures: skyboxTextures}
	assert.NoError(t, api.SkyboxRepo.Create(k))

	c := core.New(types.CreateConfig(), nil)
	token, err := c.CreateJWT(user, []types.JWTPermission{types.JWTPermissionUpload, types.JWTPermissionManagement}, time.Hour)
	assert.NoError(t, err)

	body := map[string]any{"name": testutils.CreateName(10), "base_color": "#bccad8", "textures": skyboxTextures}
	for _, tc := range []struct {
		handler func(http.ResponseWriter, *http.Request)
		method  string
	}{
		{api.Secure(api.CreateSkybox), "POST"},
		{api.Secure(api.UpdateSkybox), "PUT"},
		{api.Secure(api.DeleteSkybox), "DELETE"},
	} {
		buf, _ := json.Marshal(body)
		r := httptest.NewRequest(tc.method, "http://", bytes.NewBuffer(buf))
		r = mux.SetURLVars(r, map[string]string{"skybox_uid": k.UID})
		r.Header.Set("Authorization", token)
		w := httptest.NewRecorder()
		tc.handler(w, r)
		assert.Equal(t, 403, w.Result().StatusCode, tc.method)
	}

	stored, err := api.SkyboxRepo.GetByUID(k.UID)
	assert.NoError(t, err)
	assert.Equal(t, k.Name, stored.Name)
}
