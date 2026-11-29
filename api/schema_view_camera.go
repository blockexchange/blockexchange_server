package api

import (
	"blockexchange/types"
	"encoding/json"
	"fmt"
	"math"
	"net/http"

	"github.com/gorilla/mux"
)

// extra room around the schema for camera positions, in addition to the largest schema dimension
const viewCameraMargin = 64

// checks that the camera is usable for the schema: finite values, a direction and not too far off
func validateViewCamera(schema *types.Schema, camera *types.SchemaViewCamera) error {
	margin := float64(max(schema.SizeX, schema.SizeY, schema.SizeZ) + viewCameraMargin)
	check := func(name string, v types.Vector3) error {
		for _, c := range []struct {
			axis  string
			value float64
			size  int
		}{{"x", v.X, schema.SizeX}, {"y", v.Y, schema.SizeY}, {"z", v.Z, schema.SizeZ}} {
			if math.IsNaN(c.value) || math.IsInf(c.value, 0) {
				return fmt.Errorf("%s.%s is not a number", name, c.axis)
			}
			if c.value < -margin || c.value > float64(c.size)+margin {
				return fmt.Errorf("%s.%s is out of range", name, c.axis)
			}
		}
		return nil
	}
	if err := check("position", camera.Position); err != nil {
		return err
	}
	if err := check("target", camera.Target); err != nil {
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
