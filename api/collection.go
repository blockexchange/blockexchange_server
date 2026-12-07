package api

import (
	"blockexchange/core"
	"blockexchange/types"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gorilla/mux"
)

func (api *Api) CreateOrUpdateCollection(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	c := &types.Collection{}
	err := json.NewDecoder(r.Body).Decode(c)
	if err != nil {
		SendError(w, 400, fmt.Sprintf("json error: %s", err))
		return
	}

	// PUT /api/collection/{collection_uid}: the uid in the path wins
	if path_uid := mux.Vars(r)["collection_uid"]; path_uid != "" {
		if c.UID != "" && c.UID != path_uid {
			SendError(w, 400, "collection uid in body does not match the path")
			return
		}
		c.UID = path_uid
	}

	if !core.ValidateName(c.Name) {
		SendError(w, 405, fmt.Sprintf("invalid name '%s'", c.Name))
		return
	}

	// the collection always belongs to the caller, the user_uid in the body is ignored
	user_uid := ctx.Claims.UserUID

	var collection *types.Collection
	if c.UID == "" {
		// create
		collection = &types.Collection{UserUID: user_uid}
	} else {
		// update
		collection, err = api.Repositories.CollectionRepo.GetCollectionByUID(c.UID)
		if err != nil {
			SendError(w, 500, fmt.Sprintf("get existing collection error (update): %s", err))
			return
		}
		if collection == nil {
			SendError(w, 404, fmt.Sprintf("collection '%s' not found", c.UID))
			return
		}
		if collection.UserUID != user_uid {
			SendError(w, 403, fmt.Sprintf("not allowed to modify collection '%s', owned by '%s'", c.UID, collection.UserUID))
			return
		}
	}

	if c.UID == "" || c.Name != collection.Name {
		// new or renamed collection: the name has to be unique per user
		existing_collection, err := api.Repositories.CollectionRepo.GetCollectionByUserUIDAndName(user_uid, c.Name)
		if err != nil {
			SendError(w, 500, fmt.Sprintf("get existing collection error: %s", err))
			return
		}
		if existing_collection != nil {
			SendError(w, 405, fmt.Sprintf("collection with name '%s' already exists", c.Name))
			return
		}
	}

	// update allowed fields
	collection.Name = c.Name
	collection.Description = c.Description

	if c.UID == "" {
		err = api.Repositories.CollectionRepo.CreateCollection(collection)
	} else {
		err = api.Repositories.CollectionRepo.UpdateCollection(collection)
	}
	Send(w, collection, err)
}

func (api *Api) DeleteCollection(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	vars := mux.Vars(r)
	collection_uid := vars["collection_uid"]

	c, err := api.CollectionRepo.GetCollectionByUID(collection_uid)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("get existing collection error: %s", err))
		return
	}
	if c == nil {
		SendError(w, 404, fmt.Sprintf("collection not found '%s'", collection_uid))
		return
	}
	if c.UserUID != ctx.Claims.UserUID {
		SendError(w, 403, fmt.Sprintf("not allowed to modify collection '%s', owned by '%s'", c.UID, c.UserUID))
		return
	}

	err = api.Repositories.CollectionRepo.DeleteCollection(collection_uid)
	Send(w, true, err)
}

func (api *Api) GetCollection(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	collection_uid := vars["collection_uid"]

	c, err := api.CollectionRepo.GetCollectionByUID(collection_uid)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("get existing collection error: %s", err))
		return
	}
	if c == nil {
		SendError(w, 404, fmt.Sprintf("collection not found '%s'", collection_uid))
		return
	}

	Send(w, c, err)
}

func (api *Api) GetCollectionsByUsername(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	username := vars["username"]

	user, err := api.Repositories.UserRepo.GetUserByName(username)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("get user error: %s", err))
		return
	}
	if user == nil {
		SendError(w, 404, fmt.Sprintf("user not found '%s'", username))
		return
	}

	list, err := api.CollectionRepo.GetCollectionsByUserUID(user.UID)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("get collections error: %s", err))
		return
	}

	Send(w, list, err)
}
