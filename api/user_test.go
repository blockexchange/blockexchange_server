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
