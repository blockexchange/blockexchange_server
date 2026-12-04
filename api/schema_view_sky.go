package api

import (
	"blockexchange/types"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"unicode"

	"github.com/gorilla/mux"
)

// max length of a single skybox texture string (modifiers included)
const viewSkyMaxTextureLength = 256

var viewSkyColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// checks the sky parameters, returns the value to store: nil for the regular sky (viewer default)
func validateViewSky(sky *types.SchemaViewSky) (*types.SchemaViewSky, error) {
	if sky.BaseColor != "" && !viewSkyColorPattern.MatchString(sky.BaseColor) {
		return nil, fmt.Errorf("base_color has to be in the form #rrggbb")
	}

	switch sky.Type {
	case "regular":
		return nil, nil
	case "plain":
		if len(sky.Textures) > 0 {
			return nil, fmt.Errorf("textures are only allowed for the skybox type")
		}
	case "skybox":
		if len(sky.Textures) != 6 {
			return nil, fmt.Errorf("a skybox needs exactly 6 textures, got %d", len(sky.Textures))
		}
		for i, t := range sky.Textures {
			if t == "" {
				return nil, fmt.Errorf("texture %d is empty", i+1)
			}
			if len(t) > viewSkyMaxTextureLength {
				return nil, fmt.Errorf("texture %d is longer than %d characters", i+1, viewSkyMaxTextureLength)
			}
			for _, c := range t {
				if unicode.IsControl(c) {
					return nil, fmt.Errorf("texture %d contains control characters", i+1)
				}
			}
		}
	default:
		return nil, fmt.Errorf("unknown type '%s', expected regular, plain or skybox", sky.Type)
	}
	return sky, nil
}

// sets the sky of the 3d viewer, schema owner or admin only, returns the stored sky (null for the regular sky)
func (api *Api) SetSchemaViewSky(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	if !ctx.CheckPermission(w, types.JWTPermissionManagement) {
		return
	}
	schema := api.loadOwnedSchema(w, ctx, mux.Vars(r)["schema_uid"], true)
	if schema == nil {
		return
	}

	sky := &types.SchemaViewSky{}
	err := json.NewDecoder(r.Body).Decode(sky)
	if err != nil {
		SendError(w, http.StatusBadRequest, fmt.Sprintf("json parse error: %s", err.Error()))
		return
	}
	stored, err := validateViewSky(sky)
	if err != nil {
		SendError(w, http.StatusBadRequest, fmt.Sprintf("invalid sky: %s", err.Error()))
		return
	}

	err = api.SchemaRepo.UpdateViewSky(schema.UID, stored)
	Send(w, stored, err)
}

// clears the sky of the 3d viewer (back to the regular sky), schema owner or admin only
func (api *Api) DeleteSchemaViewSky(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	if !ctx.CheckPermission(w, types.JWTPermissionManagement) {
		return
	}
	schema := api.loadOwnedSchema(w, ctx, mux.Vars(r)["schema_uid"], true)
	if schema == nil {
		return
	}

	err := api.SchemaRepo.UpdateViewSky(schema.UID, nil)
	Send(w, true, err)
}
