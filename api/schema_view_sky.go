package api

import (
	"blockexchange/types"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
)

var viewSkyColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// checks the sky parameters, returns the value to store: nil for the regular sky (viewer default),
// {type:"plain", base_color} or {type:"skybox", skybox_uid}
func (api *Api) validateViewSky(sky *types.SchemaViewSky) (*types.SchemaViewSky, error) {
	if len(sky.Textures) > 0 {
		return nil, fmt.Errorf("textures can't be set, pick a skybox preset")
	}

	switch sky.Type {
	case "regular":
		return nil, nil
	case "plain":
		if sky.BaseColor != "" && !viewSkyColorPattern.MatchString(sky.BaseColor) {
			return nil, fmt.Errorf("base_color has to be in the form #rrggbb")
		}
		return &types.SchemaViewSky{Type: "plain", BaseColor: sky.BaseColor}, nil
	case "skybox":
		if uuid.Validate(sky.SkyboxUID) != nil {
			return nil, fmt.Errorf("unknown skybox_uid '%s'", sky.SkyboxUID)
		}
		k, err := api.SkyboxRepo.GetByUID(sky.SkyboxUID)
		if err != nil {
			return nil, err
		}
		if k == nil {
			return nil, fmt.Errorf("unknown skybox_uid '%s'", sky.SkyboxUID)
		}
		return &types.SchemaViewSky{Type: "skybox", SkyboxUID: k.UID}, nil
	default:
		return nil, fmt.Errorf("unknown type '%s', expected regular, plain or skybox", sky.Type)
	}
}

// sets the sky of the 3d viewer, schema owner or admin only, returns the resolved sky (null for the regular sky)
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
	stored, err := api.validateViewSky(sky)
	if err != nil {
		SendError(w, http.StatusBadRequest, fmt.Sprintf("invalid sky: %s", err.Error()))
		return
	}

	err = api.SchemaRepo.UpdateViewSky(schema.UID, stored)
	if SendIfError(w, err) {
		return
	}

	// resolved skybox preset, like the search returns it
	if stored != nil && stored.Type == "skybox" {
		k, err := api.SkyboxRepo.GetByUID(stored.SkyboxUID)
		if SendIfError(w, err) {
			return
		}
		stored = stored.Resolve(k)
	}
	Send(w, stored, nil)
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
