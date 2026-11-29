package api

import (
	"blockexchange/types"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gorilla/mux"
)

// extra room around the schema for camera positions, in addition to the largest schema dimension
const viewCameraMargin = 64

// checks that the camera is usable for the schema: finite values, a direction and not too far off
func validateViewCamera(schema *types.Schema, camera *types.SchemaViewCamera) error {
	if err := schema.CheckPosition("position", camera.Position, viewCameraMargin); err != nil {
		return err
	}
	if err := schema.CheckPosition("target", camera.Target, viewCameraMargin); err != nil {
		return err
	}
	if camera.Position == camera.Target {
		return fmt.Errorf("position and target are the same")
	}
	return nil
}

// sets the start view of the 3d viewer, schema owner or admin only
func (api *Api) SetSchemaViewCamera(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	if !ctx.CheckPermission(w, types.JWTPermissionManagement) {
		return
	}
	schema := api.loadOwnedSchema(w, ctx, mux.Vars(r)["schema_uid"], true)
	if schema == nil {
		return
	}

	camera := &types.SchemaViewCamera{}
	err := json.NewDecoder(r.Body).Decode(camera)
	if err != nil {
		SendError(w, http.StatusBadRequest, fmt.Sprintf("json parse error: %s", err.Error()))
		return
	}
	err = validateViewCamera(schema, camera)
	if err != nil {
		SendError(w, http.StatusBadRequest, fmt.Sprintf("invalid camera: %s", err.Error()))
		return
	}

	err = api.SchemaRepo.UpdateViewCamera(schema.UID, camera)
	Send(w, camera, err)
}

// clears the start view of the 3d viewer (back to the viewer default), schema owner or admin only
func (api *Api) DeleteSchemaViewCamera(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	if !ctx.CheckPermission(w, types.JWTPermissionManagement) {
		return
	}
	schema := api.loadOwnedSchema(w, ctx, mux.Vars(r)["schema_uid"], true)
	if schema == nil {
		return
	}

	err := api.SchemaRepo.UpdateViewCamera(schema.UID, nil)
	Send(w, true, err)
}
