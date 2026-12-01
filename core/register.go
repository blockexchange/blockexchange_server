package core

import (
	"blockexchange/notify"
	"blockexchange/types"
	"fmt"
	"time"

	"github.com/luanti-golang/oauth"

	"github.com/dchest/captcha"
	"golang.org/x/crypto/bcrypt"
)

func (c *Core) RegisterOauth(user_info *oauth.OauthUserInfo) (*types.User, error) {
	new_name := user_info.Name
	user, err := c.repos.UserRepo.GetUserByName(new_name)
	if err != nil {
		return nil, err
	}
	if user != nil {
		// a user with that name and different auth provider already exists
		// add a suffix
		i := 2
		for {
			new_name = fmt.Sprintf("%s_%d", user_info.Name, i)
			user, err = c.repos.UserRepo.GetUserByName(new_name)
			if err != nil {
				return nil, err
			}
			if user == nil {
				break
			}
			i++
			if i > 50 {
				return nil, fmt.Errorf("username register iterations exceeded %d tries, aborting", i)
			}
		}
	}

	user = &types.User{
		Created:    time.Now().UnixMilli(),
		Name:       new_name,
		Type:       types.UserType(user_info.Provider),
		Role:       c.cfg.DefaultRole,
		ExternalID: &user_info.ExternalID,
		AvatarURL:  user_info.AvatarURL,
	}
	err = c.repos.UserRepo.CreateUser(user)
	if err != nil {
		return nil, err
	}

	// TODO: deduplicate into util
	err = c.repos.AccessTokenRepo.CreateAccessToken(&types.AccessToken{
		Name:    "default",
		Created: time.Now().UnixMilli(),
		Expires: time.Now().Add(4 * 7 * 24 * time.Hour).UnixMilli(),
		Token:   CreateToken(6),
		UserUID: user.UID,
	})
	if err != nil {
		return nil, err
	}

	notify.UserSignup(user)

	return user, nil
}

func (c *Core) RegisterLocal(rr *types.RegisterRequest) (*types.User, *types.CheckRegisterResponse, error) {
	resp, err := c.CheckRegisterLocal(rr)
	if err != nil {
		return nil, nil, err
	}
	if !resp.Success {
		return nil, resp, nil
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(rr.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, nil, err
	}

	user := &types.User{
		Created: time.Now().UnixMilli(),
		Name:    rr.Name,
		Type:    types.UserTypeLocal,
		Role:    c.cfg.DefaultRole,
		Hash:    string(hash),
	}
	err = c.repos.UserRepo.CreateUser(user)
	if err != nil {
		return nil, nil, err
	}

	err = c.repos.AccessTokenRepo.CreateAccessToken(&types.AccessToken{
		Name:    "default",
		Created: time.Now().UnixMilli(),
		Expires: time.Now().Add(4 * 7 * 24 * time.Hour).UnixMilli(),
		Token:   CreateToken(6),
		UserUID: user.UID,
	})
	if err != nil {
		return nil, nil, err
	}

	notify.UserSignup(user)

	return user, resp, nil
}

func (c *Core) CheckRegisterLocal(rr *types.RegisterRequest) (*types.CheckRegisterResponse, error) {
	resp := &types.CheckRegisterResponse{
		Success: true,
	}

	if !ValidateName(rr.Name) || rr.Name == "" {
		resp.ErrInvalidUsername = true
		resp.Success = false
	}

	existing_user, err := c.repos.UserRepo.GetUserByName(rr.Name)
	if err != nil {
		return nil, err
	}
	if existing_user != nil {
		resp.ErrUsernameTaken = true
		resp.Success = false
	}

	if len(rr.Password) < 6 {
		resp.ErrPasswordTooShort = true
		resp.Success = false
	}

	if !captcha.VerifyString(rr.CaptchaID, rr.CaptchaAnswer) {
		resp.ErrCaptcha = true
		resp.Success = false
	}

	return resp, nil
}
