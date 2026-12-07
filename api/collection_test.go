package api_test

import (
	"blockexchange/testutils"
	"blockexchange/types"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCreateOrUpdateCollection(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)
	other := testutils.CreateUser(api.UserRepo, t, nil)
	name := testutils.CreateName(10)

	call := func(as *types.User, path_uid string, c *types.Collection) *httptest.ResponseRecorder {
		var vars map[string]string
		if path_uid != "" {
			vars = map[string]string{"collection_uid": path_uid}
		}
		w, r := testutils.CreatePOSTRequest(t, vars, c)
		loginWithPermissions(t, r, as, uiPermissions...)
		api.Secure(api.CreateOrUpdateCollection)(w, r)
		return w
	}
	decode := func(w *httptest.ResponseRecorder) *types.Collection {
		c := &types.Collection{}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), c))
		return c
	}

	// create, without user_uid in the body
	w := call(user, "", &types.Collection{Name: name})
	assert.Equal(t, 200, w.Result().StatusCode)
	created := decode(w)
	assert.NotEmpty(t, created.UID)
	assert.Equal(t, user.UID, created.UserUID)

	// same name for the same user, also with a spoofed user_uid
	w = call(user, "", &types.Collection{Name: name})
	assert.Equal(t, 405, w.Result().StatusCode)
	w = call(user, "", &types.Collection{Name: name, UserUID: other.UID})
	assert.Equal(t, 405, w.Result().StatusCode)

	// same name for another user, the user_uid in the body is ignored
	w = call(other, "", &types.Collection{Name: name, UserUID: user.UID})
	assert.Equal(t, 200, w.Result().StatusCode)
	other_collection := decode(w)
	assert.Equal(t, other.UID, other_collection.UserUID)

	// update the description with an unchanged name, uid from the path
	w = call(user, created.UID, &types.Collection{Name: name, Description: "my castles"})
	assert.Equal(t, 200, w.Result().StatusCode)
	stored, err := api.CollectionRepo.GetCollectionByUID(created.UID)
	assert.NoError(t, err)
	assert.Equal(t, "my castles", stored.Description)
	assert.Equal(t, user.UID, stored.UserUID)

	// path and body uid mismatch
	w = call(user, created.UID, &types.Collection{UID: other_collection.UID, Name: name})
	assert.Equal(t, 400, w.Result().StatusCode)

	// rename
	new_name := testutils.CreateName(10)
	w = call(user, "", &types.Collection{UID: created.UID, Name: new_name})
	assert.Equal(t, 200, w.Result().StatusCode)
	stored, err = api.CollectionRepo.GetCollectionByUID(created.UID)
	assert.NoError(t, err)
	assert.Equal(t, new_name, stored.Name)

	// collection of another user
	w = call(user, other_collection.UID, &types.Collection{Name: testutils.CreateName(10)})
	assert.Equal(t, 403, w.Result().StatusCode)
}
