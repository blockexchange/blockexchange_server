package api

import (
	"blockexchange/core"
	"blockexchange/notify"
	"blockexchange/types"
	"encoding/json"
	"fmt"
	"net/http"
	"unicode/utf8"

	"github.com/gorilla/mux"
	"golang.org/x/crypto/bcrypt"
)

// get user
func (api *Api) GetUser(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	user_uid := vars["user_uid"]

	user, err := api.UserRepo.GetUserByUID(user_uid)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("get user error: %s", err.Error()))
		return
	}
	if user == nil {
		SendError(w, 404, fmt.Sprintf("user not found: %s", user_uid))
		return
	}

	Send(w, user, nil)
}

func (api *Api) CountUserSchemaStars(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	user_uid := vars["user_uid"]

	c, err := api.Repositories.SchemaStarRepo.CountByUserUID(user_uid)
	Send(w, c, err)
}

func (api *Api) CountUsers(w http.ResponseWriter, r *http.Request) {
	count, err := api.UserRepo.CountUsers()
	Send(w, count, err)
}

func (api *Api) SearchUsers(w http.ResponseWriter, r *http.Request) {
	search := &types.UserSearch{}
	err := json.NewDecoder(r.Body).Decode(search)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("search parse error: %s", err.Error()))
		return
	}

	result := []*types.User{}

	if search.Name != nil {
		// search by name
		user, err := api.UserRepo.GetUserByName(*search.Name)
		if err != nil {
			SendError(w, 500, fmt.Sprintf("search error: %s", err.Error()))
			return
		}
		if user != nil {
			result = append(result, user)
		}
	} else {
		// get all
		limit := 20
		offset := 0
		if search.Limit != nil && *search.Limit < 100 {
			limit = *search.Limit
		}
		if search.Offset != nil && *search.Offset >= 0 {
			offset = *search.Offset
		}

		result, err = api.UserRepo.GetUsers(limit, offset)
		if err != nil {
			SendError(w, 500, fmt.Sprintf("search-all error: %s", err.Error()))
			return
		}
	}

	Send(w, result, nil)
}

// checks that the caller may change the account of the given user: the user itself or an admin, with a ui token.
// Writes the error response and returns false otherwise.
func checkUserAccess(w http.ResponseWriter, ctx *SecureContext, user_uid string, msg string) bool {
	// account changes need a ui (management) token, mod tokens from an access token only upload schematics
	if !ctx.CheckPermission(w, types.JWTPermissionManagement) {
		return false
	}
	if !ctx.HasPermission(types.JWTPermissionAdmin) && ctx.Claims.UserUID != user_uid {
		SendError(w, 403, msg)
		return false
	}
	return true
}

// save changed user (name, permissions)
func (api *Api) SaveUser(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	vars := mux.Vars(r)
	user_uid := vars["user_uid"]
	claims := ctx.Claims

	// authorize the user that gets changed (from the path), not the uid in the body
	if !checkUserAccess(w, ctx, user_uid, fmt.Sprintf("not authorized to change user '%s'", user_uid)) {
		return
	}

	sent_user := &types.User{}
	err := json.NewDecoder(r.Body).Decode(sent_user)
	if err != nil {
		SendError(w, 400, fmt.Sprintf("user decode error: %s", err.Error()))
		return
	}
	if sent_user.UID != "" && sent_user.UID != user_uid {
		SendError(w, 400, "user uid in body does not match the path")
		return
	}

	user, err := api.UserRepo.GetUserByUID(user_uid)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("get user error: %s", err.Error()))
		return
	}
	if user == nil {
		SendError(w, 404, fmt.Sprintf("user not found: %s", user_uid))
		return
	}

	if claims.HasPermission(types.JWTPermissionAdmin) {
		// admin can save permissions
		user.Role = sent_user.Role
	}

	if sent_user.Name != user.Name {
		// name change, check conditions

		// valid name
		if !core.ValidateName(sent_user.Name) {
			SendError(w, 500, "invalid new name")
			return
		}

		// name available
		new_name_user, err := api.UserRepo.GetUserByName(sent_user.Name)
		if err != nil {
			SendError(w, 500, fmt.Sprintf("get user by new name error: %s", err.Error()))
			return
		}
		if new_name_user != nil {
			SendError(w, 500, fmt.Sprintf("user with name '%s' is already registered", sent_user.Name))
			return
		}

		user.Name = sent_user.Name
	}

	err = api.UserRepo.UpdateUser(user)
	Send(w, user, err)
}

func (api *Api) ChangePassword(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	vars := mux.Vars(r)
	user_uid := vars["user_uid"]

	if !checkUserAccess(w, ctx, user_uid, "unauthorized to change the password of another user") {
		return
	}

	chpwd := &types.ChangePassword{}
	err := json.NewDecoder(r.Body).Decode(chpwd)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("json parse error: %s", err.Error()))
		return
	}

	if len(chpwd.NewPassword) == 0 {
		SendError(w, 500, "new password empty")
		return
	}

	user, err := api.UserRepo.GetUserByUID(user_uid)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("get user error: %s", err.Error()))
		return
	}
	if user == nil {
		SendError(w, 404, fmt.Sprintf("user not found: %s", user_uid))
		return
	}

	if user.Type != types.UserTypeLocal {
		SendError(w, 500, fmt.Sprintf("user type mismatch: %s", user.Type))
		return
	}

	if !ctx.HasPermission(types.JWTPermissionAdmin) {
		// check old password
		err = bcrypt.CompareHashAndPassword([]byte(user.Hash), []byte(chpwd.OldPassword))
		if err != nil {
			SendError(w, 401, err.Error())
			return
		}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(chpwd.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("hash error: %s", err.Error()))
		return
	}

	// save new password
	user.Hash = string(hash)
	err = api.UserRepo.UpdateUser(user)
	Send(w, true, err)
}

func (api *Api) UnlinkOauth(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	vars := mux.Vars(r)
	user_uid := vars["user_uid"]

	if !checkUserAccess(w, ctx, user_uid, "unauthorized to unlink another user") {
		return
	}

	chpwd := &types.ChangePassword{}
	err := json.NewDecoder(r.Body).Decode(chpwd)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("json parse error: %s", err.Error()))
		return
	}

	if len(chpwd.NewPassword) == 0 {
		SendError(w, 500, "new password empty")
		return
	}

	user, err := api.UserRepo.GetUserByUID(user_uid)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("get user error: %s", err.Error()))
		return
	}
	if user == nil {
		SendError(w, 404, fmt.Sprintf("user not found: %s", user_uid))
		return
	}

	if user.Type == types.UserTypeLocal {
		SendError(w, 500, fmt.Sprintf("user type mismatch: %s", user.Type))
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(chpwd.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("hash error: %s", err.Error()))
		return
	}

	// save user with new password
	user.Hash = string(hash)
	user.Type = types.UserTypeLocal
	err = api.UserRepo.UpdateUser(user)
	Send(w, true, err)
}

func (api *Api) SetUserBio(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	vars := mux.Vars(r)
	user_uid := vars["user_uid"]

	if !checkUserAccess(w, ctx, user_uid, "unauthorized to change the bio of another user") {
		return
	}

	req := &types.UserBio{}
	err := json.NewDecoder(r.Body).Decode(req)
	if err != nil {
		SendError(w, 400, fmt.Sprintf("json parse error: %s", err.Error()))
		return
	}
	if utf8.RuneCountInString(req.Bio) > types.UserBioMaxLength {
		SendError(w, 400, fmt.Sprintf("bio too long, max %d characters", types.UserBioMaxLength))
		return
	}

	user, err := api.UserRepo.GetUserByUID(user_uid)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("get user error: %s", err.Error()))
		return
	}
	if user == nil {
		SendError(w, 404, fmt.Sprintf("user not found: %s", user_uid))
		return
	}

	err = api.UserRepo.UpdateBio(user_uid, req.Bio)
	if err == nil && user.Bio != req.Bio {
		user.Bio = req.Bio
		notify.UserBioUpdated(user)
	}
	user.Bio = req.Bio
	Send(w, user, err)
}
