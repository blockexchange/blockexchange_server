package api_test

import (
	"blockexchange/api"
	"blockexchange/testutils"
	"blockexchange/types"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func newSchemaRequest(t *testing.T, a *api.Api, user *types.User, permissions []types.JWTPermission, req *types.SchemaNewRequest) (int, *types.Schema) {
	w, r := testutils.CreatePOSTRequest(t, nil, req)
	a.CreateSchemaFromTemplate(w, r, &api.SecureContext{
		Claims: &types.Claims{Username: user.Name, UserUID: user.UID, Permissions: permissions},
	})
	if w.Result().StatusCode != 200 {
		return w.Result().StatusCode, nil
	}
	schema := &types.Schema{}
	assert.NoError(t, json.NewDecoder(w.Body).Decode(schema))
	return w.Result().StatusCode, schema
}

var uploadPermission = []types.JWTPermission{types.JWTPermissionUpload}

func TestGetSchemaTemplates(t *testing.T) {
	a := NewTestApi(t)
	w, r := testutils.CreateGETRequest(t, nil)
	a.GetSchemaTemplates(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)

	list := []*types.SchemaTemplate{}
	assert.NoError(t, json.NewDecoder(w.Body).Decode(&list))
	assert.True(t, len(list) >= 2)
}

func TestCreateSchemaFromTemplateEmpty(t *testing.T) {
	a := NewTestApi(t)
	user := testutils.CreateUser(a.UserRepo, t, nil)

	status, schema := newSchemaRequest(t, a, user, uploadPermission, &types.SchemaNewRequest{
		Name: "empty", SizeX: 30, SizeY: 20, SizeZ: 10, Template: "empty",
	})
	assert.Equal(t, 200, status)
	assert.NotNil(t, schema)
	assert.Equal(t, "empty", schema.Name)
	assert.True(t, schema.Complete)
	assert.Equal(t, 30, schema.SizeX)
	assert.Equal(t, 20, schema.SizeY)
	assert.Equal(t, 10, schema.SizeZ)
	assert.Equal(t, 0, schema.TotalParts)

	deps, err := a.SchemaModDependencyRepo.GetBySchemaUID(schema.UID)
	assert.NoError(t, err)
	assert.Empty(t, deps)

	// the name is taken: a number is appended
	status, schema = newSchemaRequest(t, a, user, uploadPermission, &types.SchemaNewRequest{
		Name: "empty", SizeX: 1, SizeY: 1, SizeZ: 1, Template: "empty",
	})
	assert.Equal(t, 200, status)
	assert.Equal(t, "empty_2", schema.Name)
}

func TestCreateSchemaFromTemplateCorners(t *testing.T) {
	a := NewTestApi(t)
	user := testutils.CreateUser(a.UserRepo, t, nil)

	status, schema := newSchemaRequest(t, a, user, uploadPermission, &types.SchemaNewRequest{
		Name: "corners", SizeX: 40, SizeY: 20, SizeZ: 40, Template: "minetest_game_worldedit", Description: "my build",
	})
	assert.Equal(t, 200, status)
	assert.NotNil(t, schema)
	assert.Equal(t, "my build", schema.Description)
	assert.Equal(t, 8, schema.TotalParts)

	deps, err := a.SchemaModDependencyRepo.GetBySchemaUID(schema.UID)
	assert.NoError(t, err)
	assert.Len(t, deps, 3)
	assert.True(t, types.HasGameDependency(deps))

	mods, err := a.SchemaModRepo.GetSchemaModsBySchemaUID(schema.UID)
	assert.NoError(t, err)
	assert.Len(t, mods, 1)
	assert.Equal(t, "default", mods[0].ModName)
}

func TestCreateSchemaFromTemplateInvalid(t *testing.T) {
	a := NewTestApi(t)
	user := testutils.CreateUser(a.UserRepo, t, nil)

	valid := types.SchemaNewRequest{Name: "x", SizeX: 10, SizeY: 10, SizeZ: 10, Template: "empty"}

	// no upload permission
	status, _ := newSchemaRequest(t, a, user, nil, &valid)
	assert.Equal(t, 403, status)

	for _, mod := range []func(r *types.SchemaNewRequest){
		func(r *types.SchemaNewRequest) { r.Template = "nope" },
		func(r *types.SchemaNewRequest) { r.Name = "" },
		func(r *types.SchemaNewRequest) { r.Name = "a b" },
		func(r *types.SchemaNewRequest) { r.SizeX = 0 },
		func(r *types.SchemaNewRequest) { r.SizeY = -1 },
		func(r *types.SchemaNewRequest) { r.SizeZ = 501 },
	} {
		req := valid
		mod(&req)
		status, _ := newSchemaRequest(t, a, user, uploadPermission, &req)
		assert.Equal(t, 400, status, "%+v", req)
	}
}

// a schematic without parts (empty template) can be exported in all formats
func TestCreateSchemaFromTemplateEmptyExport(t *testing.T) {
	a := NewTestApi(t)
	user := testutils.CreateUser(a.UserRepo, t, nil)

	status, schema := newSchemaRequest(t, a, user, uploadPermission, &types.SchemaNewRequest{
		Name: "empty", SizeX: 20, SizeY: 20, SizeZ: 20, Template: "empty",
	})
	assert.Equal(t, 200, status)

	for name, handler := range map[string]func(w http.ResponseWriter, r *http.Request){
		"we":  a.ExportWorldeditSchema,
		"bx":  a.ExportBXSchema,
		"mts": a.ExportMTSSchema,
	} {
		w, r := testutils.CreateGETRequest(t, map[string]string{"schema_uid": schema.UID, "filename": "empty." + name})
		handler(w, r)
		assert.Equal(t, 200, w.Result().StatusCode, name)
	}
}
