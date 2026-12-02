package api

import (
	"blockexchange/core"
	"blockexchange/types"
	"net/http"
	"time"

	"github.com/luanti-golang/oauth"
	"github.com/sirupsen/logrus"
)

func (api *Api) OauthCallback(w http.ResponseWriter, r *http.Request, user_info *oauth.OauthUserInfo) error {
	log := logrus.WithFields(logrus.Fields{
		"provider":    user_info.Provider,
		"external_id": user_info.ExternalID,
		"name":        user_info.Name,
	})

	user, err := api.UserRepo.GetUserByExternalIdAndType(user_info.ExternalID, types.UserType(user_info.Provider))
	if err != nil {
		log.WithError(err).Error("oauth: user lookup failed")
		SendError(w, 500, err.Error())
		return nil
	}

	if user == nil {
		// create new user
		user, err = api.core.RegisterOauth(user_info)
		if err != nil {
			log.WithError(err).Error("oauth: user registration failed")
			SendError(w, 500, err.Error())
			return nil
		}
		log.WithField("username", user.Name).Info("oauth: registered new user")

	} else {
		// update user
		user.AvatarURL = user_info.AvatarURL
		err = api.UserRepo.UpdateUser(user)
		if err != nil {
			log.WithError(err).WithField("username", user.Name).Error("oauth: user update failed")
			SendError(w, 500, err.Error())
			return nil
		}
	}

	perms := core.GetPermissions(user, true)
	dur := time.Duration(7 * 24 * time.Hour)

	token, err := api.core.CreateJWT(user, perms, dur)
	if err != nil {
		log.WithError(err).WithField("username", user.Name).Error("oauth: jwt creation failed")
		return err
	}
	api.core.SetClaims(w, token, dur)

	log.WithField("username", user.Name).Debug("oauth: login successful")

	target := api.cfg.BaseURL + "/#/profile"
	http.Redirect(w, r, target, http.StatusSeeOther)

	return nil
}
