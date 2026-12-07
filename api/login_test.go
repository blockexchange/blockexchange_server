package api_test

import (
	"blockexchange/testutils"
	"blockexchange/types"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestGetLoginRenew(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, &types.User{Role: types.UserRoleAdmin})

	call := func(u *types.User, permissions []types.JWTPermission) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://localhost/api/login?renew=true", nil)
		loginWithPermissions(t, r, u, permissions...)
		api.GetLogin(w, r)
		return w
	}

	// mod token of an admin: claims as they are, no renewed (ui/admin) token
	w := call(user, modPermissions)
	assert.Equal(t, 200, w.Result().StatusCode)
	assert.Empty(t, w.Result().Cookies())
	claims := &types.Claims{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), claims))
	assert.Equal(t, user.UID, claims.UserUID)
	assert.ElementsMatch(t, modPermissions, claims.Permissions)

	// ui token: renewed
	w = call(user, uiPermissions)
	assert.Equal(t, 200, w.Result().StatusCode)
	assert.Len(t, w.Result().Cookies(), 1)
	assert.NotEmpty(t, w.Result().Cookies()[0].Value)

	// ui token of a removed user
	w = call(&types.User{UID: uuid.NewString(), Name: testutils.CreateName(10)}, uiPermissions)
	assert.Equal(t, 401, w.Result().StatusCode)
}
