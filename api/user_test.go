package api_test

import (
	"blockexchange/api"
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

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
)

func TestSetUserBio(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)
	other := testutils.CreateUser(api.UserRepo, t, nil)

	// login without the admin permission
	login := func(r *http.Request, u *types.User) {
		c := core.New(types.CreateConfig(), nil)
		token, err := c.CreateJWT(u, []types.JWTPermission{types.JWTPermissionUpload, types.JWTPermissionManagement}, time.Hour)
		assert.NoError(t, err)
		r.Header.Set("Authorization", token)
	}

	call := func(as *types.User, bio string) *httptest.ResponseRecorder {
		buf, _ := json.Marshal(types.UserBio{Bio: bio})
		r := httptest.NewRequest("POST", "http://", bytes.NewBuffer(buf))
		r = mux.SetURLVars(r, map[string]string{"user_uid": user.UID})
		login(r, as)
		w := httptest.NewRecorder()
		api.Secure(api.SetUserBio)(w, r)
		return w
	}

	// own bio, multibyte characters count as one
	bio := strings.Repeat("ä", types.UserBioMaxLength)
	w := call(user, bio)
	assert.Equal(t, 200, w.Result().StatusCode)
	res := &types.User{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), res))
	assert.Equal(t, bio, res.Bio)

	stored, err := api.UserRepo.GetUserByUID(user.UID)
	assert.NoError(t, err)
	assert.Equal(t, bio, stored.Bio)

	// too long
	w = call(user, bio+"a")
	assert.Equal(t, 400, w.Result().StatusCode)

	// another user
	w = call(other, "hacked")
	assert.Equal(t, 403, w.Result().StatusCode)

	stored, err = api.UserRepo.GetUserByUID(user.UID)
	assert.NoError(t, err)
	assert.Equal(t, bio, stored.Bio)

	// clear
	w = call(user, "")
	assert.Equal(t, 200, w.Result().StatusCode)
	stored, err = api.UserRepo.GetUserByUID(user.UID)
	assert.NoError(t, err)
	assert.Equal(t, "", stored.Bio)
}

// package level, the api variable in the tests shadows the package
type secureHandler = api.SecureHandler

// sets a jwt with the given permissions as Authorization header
func loginWithPermissions(t *testing.T, r *http.Request, u *types.User, permissions ...types.JWTPermission) {
	c := core.New(types.CreateConfig(), nil)
	token, err := c.CreateJWT(u, permissions, time.Hour)
	assert.NoError(t, err)
	r.Header.Set("Authorization", token)
}

// permissions of a ui token (non-admin) and of a mod token from an access token
var (
	uiPermissions  = []types.JWTPermission{types.JWTPermissionUpload, types.JWTPermissionOverwrite, types.JWTPermissionManagement}
	modPermissions = []types.JWTPermission{types.JWTPermissionUpload, types.JWTPermissionOverwrite}
)

func TestSaveUserAuthorization(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)
	victim := testutils.CreateUser(api.UserRepo, t, nil)
	victim_name := victim.Name

	call := func(path_uid string, body *types.User, permissions []types.JWTPermission) *httptest.ResponseRecorder {
		w, r := testutils.CreatePOSTRequest(t, map[string]string{"user_uid": path_uid}, body)
		loginWithPermissions(t, r, user, permissions...)
		api.Secure(api.SaveUser)(w, r)
		return w
	}

	// own uid in the body, other user in the path
	w := call(victim.UID, &types.User{UID: user.UID, Name: testutils.CreateName(10)}, uiPermissions)
	assert.Equal(t, 403, w.Result().StatusCode)

	// other user in path and body
	w = call(victim.UID, &types.User{UID: victim.UID, Name: testutils.CreateName(10)}, uiPermissions)
	assert.Equal(t, 403, w.Result().StatusCode)

	stored, err := api.UserRepo.GetUserByUID(victim.UID)
	assert.NoError(t, err)
	assert.Equal(t, victim_name, stored.Name)

	// own user in the path, other user in the body
	w = call(user.UID, &types.User{UID: victim.UID, Name: testutils.CreateName(10)}, uiPermissions)
	assert.Equal(t, 400, w.Result().StatusCode)

	// mod token
	w = call(user.UID, &types.User{UID: user.UID, Name: testutils.CreateName(10)}, modPermissions)
	assert.Equal(t, 403, w.Result().StatusCode)

	// own rename with a ui token
	new_name := testutils.CreateName(10)
	w = call(user.UID, &types.User{UID: user.UID, Name: new_name}, uiPermissions)
	assert.Equal(t, 200, w.Result().StatusCode)
	stored, err = api.UserRepo.GetUserByUID(user.UID)
	assert.NoError(t, err)
	assert.Equal(t, new_name, stored.Name)
}

func TestUserAccountChangesNeedUIToken(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)

	handlers := map[string]secureHandler{
		"changepassword": api.ChangePassword,
		"unlink-oauth":   api.UnlinkOauth,
		"bio":            api.SetUserBio,
	}
	body := map[string]string{"old_password": "x", "new_password": "secret123", "bio": "hacked"}

	for name, h := range handlers {
		w, r := testutils.CreatePOSTRequest(t, map[string]string{"user_uid": user.UID}, body)
		loginWithPermissions(t, r, user, modPermissions...)
		api.Secure(h)(w, r)
		assert.Equal(t, 403, w.Result().StatusCode, name)
	}

	stored, err := api.UserRepo.GetUserByUID(user.UID)
	assert.NoError(t, err)
	assert.Equal(t, "", stored.Bio)
	assert.Equal(t, user.Hash, stored.Hash)
}

func TestChangePasswordUnknownUser(t *testing.T) {
	api := NewTestApi(t)
	admin := &types.User{UID: uuid.NewString(), Name: testutils.CreateName(10)}

	for _, h := range []secureHandler{api.ChangePassword, api.UnlinkOauth} {
		w, r := testutils.CreatePOSTRequest(t, map[string]string{"user_uid": uuid.NewString()}, map[string]string{"new_password": "secret123"})
		loginWithPermissions(t, r, admin, append(uiPermissions, types.JWTPermissionAdmin)...)
		api.Secure(h)(w, r)
		assert.Equal(t, 404, w.Result().StatusCode)
	}
}

func TestAccessTokensNeedUIToken(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)

	w, r := testutils.CreateGETRequest(t, nil)
	loginWithPermissions(t, r, user, modPermissions...)
	api.Secure(api.GetAccessTokens)(w, r)
	assert.Equal(t, 403, w.Result().StatusCode)

	w, r = testutils.CreatePOSTRequest(t, nil, types.AccessToken{Name: "x", Expires: time.Now().Add(time.Hour).UnixMilli()})
	loginWithPermissions(t, r, user, modPermissions...)
	api.Secure(api.CreateAccessToken)(w, r)
	assert.Equal(t, 403, w.Result().StatusCode)

	w, r = testutils.CreateDELETERequest(t, map[string]string{"id": uuid.NewString()})
	loginWithPermissions(t, r, user, modPermissions...)
	api.Secure(api.DeleteAccessToken)(w, r)
	assert.Equal(t, 403, w.Result().StatusCode)

	// ui token
	w, r = testutils.CreateGETRequest(t, nil)
	loginWithPermissions(t, r, user, uiPermissions...)
	api.Secure(api.GetAccessTokens)(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)
}
