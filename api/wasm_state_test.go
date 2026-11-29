package api_test

import (
	"blockexchange/api"
	"blockexchange/testutils"
	"blockexchange/types"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
)

func TestWasmState(t *testing.T) {
	a := NewTestApi(t)
	owner := testutils.CreateUser(a.UserRepo, t, nil)
	other := testutils.CreateUser(a.UserRepo, t, nil)
	admin := testutils.CreateUser(a.UserRepo, t, nil)
	schema := testutils.CreateSchema(a.SchemaRepo, t, owner, &types.Schema{
		Name:  testutils.CreateName(10),
		SizeX: 20,
		SizeY: 10,
		SizeZ: 30,
	})

	call := func(handler api.SecureHandler, method string, user *types.User, body string, perms ...types.JWTPermission) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://", strings.NewReader(body))
		r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
		loginWith(t, r, user, perms...)
		w := httptest.NewRecorder()
		a.Secure(handler)(w, r)
		return w
	}
	get := func(user *types.User, perms ...types.JWTPermission) *types.SchemaWasmState {
		w := call(a.GetWasmState, "GET", user, "", perms...)
		if w.Code == 404 {
			return nil
		}
		assert.Equal(t, 200, w.Code)
		state := &types.SchemaWasmState{}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), state))
		return state
	}
	put := func(user *types.User, player *types.WasmPlayerState, perms ...types.JWTPermission) *httptest.ResponseRecorder {
		buf, _ := json.Marshal(player)
		return call(a.SetWasmState, "PUT", user, string(buf), perms...)
	}

	assert.Nil(t, get(owner))

	player := &types.WasmPlayerState{
		Position:   &types.Vector3{X: 10.5, Y: 3, Z: -2},
		Yaw:        1.5,
		Pitch:      -0.25,
		WieldIndex: 4,
		Inventory:  map[string][]string{"main": {"default:stone 99", "", "default:torch 10"}, "craft": {"", ""}},
		WorldEdit:  &types.WasmWorldEditState{Pos1: &types.Vector3{}, Pos2: &types.Vector3{X: 19, Y: 9, Z: 29}},
		Meta:       map[string]string{"skybox:skybox": "dark"},
	}

	// owner
	w := put(owner, player)
	assert.Equal(t, 200, w.Code)
	state := get(owner)
	assert.NotNil(t, state)
	assert.Equal(t, player, state.State)
	assert.Equal(t, schema.UID, state.SchemaUID)
	assert.Equal(t, owner.UID, state.UserUID)
	assert.Greater(t, state.Updated, int64(0))

	// another user
	assert.Equal(t, 403, put(other, player).Code)
	assert.Equal(t, 403, call(a.GetWasmState, "GET", other, "").Code)
	assert.Equal(t, 403, call(a.DeleteWasmState, "DELETE", other, "").Code)

	// admin: an own state, the one of the owner is unchanged
	assert.Nil(t, get(admin, types.JWTPermissionAdmin))
	admin_player := &types.WasmPlayerState{WieldIndex: 1}
	assert.Equal(t, 200, put(admin, admin_player, types.JWTPermissionAdmin).Code)
	assert.Equal(t, admin_player, get(admin, types.JWTPermissionAdmin).State)
	assert.Equal(t, player, get(owner).State)

	// invalid
	assert.Equal(t, 400, call(a.SetWasmState, "PUT", owner, "{").Code)
	assert.Equal(t, 400, put(owner, &types.WasmPlayerState{Position: &types.Vector3{X: 500}}).Code)
	assert.Equal(t, 400, put(owner, &types.WasmPlayerState{Yaw: 10}).Code)
	assert.Equal(t, 400, put(owner, &types.WasmPlayerState{Inventory: map[string][]string{"Main": {}}}).Code)
	// too large
	big := &types.WasmPlayerState{Inventory: map[string][]string{"main": {}}}
	for range 10 {
		big.Inventory["main"] = append(big.Inventory["main"], strings.Repeat("x", 30*1024))
	}
	assert.Equal(t, 413, put(owner, big).Code)
	assert.Equal(t, player, get(owner).State)

	// delete
	w = call(a.DeleteWasmState, "DELETE", owner, "")
	assert.Equal(t, 200, w.Code)
	assert.Nil(t, get(owner))
	assert.NotNil(t, get(admin, types.JWTPermissionAdmin))
	// idempotent
	assert.Equal(t, 200, call(a.DeleteWasmState, "DELETE", owner, "").Code)

	// unknown schema
	r := httptest.NewRequest("PUT", "http://", bytes.NewBufferString("{}"))
	r = mux.SetURLVars(r, map[string]string{"schema_uid": "00000000-0000-0000-0000-000000000000"})
	loginWith(t, r, owner)
	w = httptest.NewRecorder()
	a.Secure(a.SetWasmState)(w, r)
	assert.Equal(t, 404, w.Code)
}
