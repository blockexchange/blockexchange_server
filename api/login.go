package api

import (
	"blockexchange/core"
	"blockexchange/types"
	"encoding/json"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func (api *Api) DoLogin(w http.ResponseWriter, r *http.Request) {
	login := types.Login{}
	err := json.NewDecoder(r.Body).Decode(&login)
	if SendIfError(w, err) {
		return
	}

	user, err := api.Repositories.UserRepo.GetUserByName(login.Username)
	if SendIfError(w, err) {
		return
	}
	if user == nil {
		SendError(w, 404, "user not found")
		return
	}
	if user.Type != types.UserTypeLocal {
		SendError(w, 405, "not a local user")
		return
	}
	err = bcrypt.CompareHashAndPassword([]byte(user.Hash), []byte(login.Password))
	if err != nil {
		SendError(w, 401, err.Error())
		return
	}

	permissions := core.GetPermissions(user, true)
	dur := time.Duration(7 * 24 * time.Hour)
	token, err := api.core.CreateJWT(user, permissions, dur)
	if SendIfError(w, err) {
		return
	}

	api.core.SetClaims(w, token, dur)
	Send(w, core.CreateClaims(user, permissions), nil)
}

func (api *Api) GetLogin(w http.ResponseWriter, r *http.Request) {
	c, err := api.core.GetClaims(r)
	if err == core.ErrUnauthorized {
		w.WriteHeader(401)
		return
	}
	if c == nil || c.UserUID == "" {
		api.core.RemoveClaims(w)
		Send(w, nil, err)
		return
	}

	if !c.HasPermission(types.JWTPermissionManagement) {
		// mod token (from an access token): return the claims as they are, it must never be renewed or
		// turned into a ui token (that would outlive the access token and add the management/admin permissions)
		Send(w, c, nil)
		return
	}

	if r.URL.Query().Get("renew") == "true" || c.ExpiresAt.Before(time.Now().Add(1*time.Hour)) {
		// renew claims
		user, err := api.UserRepo.GetUserByUID(c.UserUID)
		if SendIfError(w, err) {
			return
		}
		if user == nil {
			// user removed in the meantime
			api.core.RemoveClaims(w)
			SendError(w, http.StatusUnauthorized, "user not found")
			return
		}
		dur := time.Duration(7 * 24 * time.Hour)
		permissions := core.GetPermissions(user, true)
		token, err := api.core.CreateJWT(user, permissions, dur)
		if SendIfError(w, err) {
			return
		}
		api.core.SetClaims(w, token, dur)
		c = core.CreateClaims(user, permissions)
	}
	Send(w, c, err)
}

func (api *Api) Logout(w http.ResponseWriter, r *http.Request) {
	api.core.RemoveClaims(w)
}
