package api_test

import (
	"blockexchange/core"
	"blockexchange/testutils"
	"blockexchange/types"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
)

func TestSchemaViewCamera(t *testing.T) {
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

	set := func(as *types.User, camera *types.SchemaViewCamera) *httptest.ResponseRecorder {
		buf, _ := json.Marshal(camera)
		r := httptest.NewRequest("PUT", "http://", bytes.NewBuffer(buf))
		r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
		login(r, as)
		w := httptest.NewRecorder()
		api.Secure(api.SetSchemaViewCamera)(w, r)
		return w
	}

	stored := func() *types.SchemaViewCamera {
		s, err := api.SchemaRepo.GetSchemaByUID(schema.UID)
		assert.NoError(t, err)
		return s.ViewCamera
	}

	camera := &types.SchemaViewCamera{
		Position: types.Vector3{X: -10.5, Y: 15, Z: 40.25},
		Target:   types.Vector3{X: 10, Y: 5, Z: 15},
	}

	// owner
	w := set(user, camera)
	assert.Equal(t, 200, w.Result().StatusCode)
	res := &types.SchemaViewCamera{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), res))
	assert.Equal(t, camera, res)
	assert.Equal(t, camera, stored())

	// another user
	w = set(other, &types.SchemaViewCamera{Target: types.Vector3{X: 1}})
	assert.Equal(t, 403, w.Result().StatusCode)
	assert.Equal(t, camera, stored())

	// out of range (margin: 30 + 64)
	w = set(user, &types.SchemaViewCamera{Position: types.Vector3{X: 20 + 95}})
	assert.Equal(t, 400, w.Result().StatusCode)
	w = set(user, &types.SchemaViewCamera{Position: types.Vector3{Y: -95}})
	assert.Equal(t, 400, w.Result().StatusCode)

	// no direction
	w = set(user, &types.SchemaViewCamera{Position: types.Vector3{X: 1}, Target: types.Vector3{X: 1}})
	assert.Equal(t, 400, w.Result().StatusCode)
	assert.Equal(t, camera, stored())

	// delete, another user
	r := httptest.NewRequest("DELETE", "http://", nil)
	r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
	login(r, other)
	w = httptest.NewRecorder()
	api.Secure(api.DeleteSchemaViewCamera)(w, r)
	assert.Equal(t, 403, w.Result().StatusCode)
	assert.Equal(t, camera, stored())

	// delete, owner
	r = httptest.NewRequest("DELETE", "http://", nil)
	r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
	login(r, user)
	w = httptest.NewRecorder()
	api.Secure(api.DeleteSchemaViewCamera)(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)
	assert.Nil(t, stored())
}
