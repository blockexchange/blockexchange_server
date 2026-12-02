package api

import (
	"blockexchange/core"
	"blockexchange/types"
	"encoding/json"
	"errors"
	"net/http"
)

// returns the predefined templates for new schematics
func (api *Api) GetSchemaTemplates(w http.ResponseWriter, r *http.Request) {
	Send(w, core.SchemaTemplates, nil)
}

// creates a new schematic with a custom size from a template
func (api *Api) CreateSchemaFromTemplate(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	if !ctx.CheckPermission(w, types.JWTPermissionUpload) {
		return
	}

	req := &types.SchemaNewRequest{}
	err := json.NewDecoder(r.Body).Decode(req)
	if err != nil {
		SendError(w, http.StatusBadRequest, err.Error())
		return
	}

	schema, err := api.core.CreateSchemaFromTemplate(ctx.Claims.Username, req)
	if errors.Is(err, core.ErrInvalidSchemaTemplateRequest) {
		SendError(w, http.StatusBadRequest, err.Error())
		return
	}
	if SendIfError(w, err) {
		return
	}

	schema, err = api.core.PostImport(schema)
	Send(w, schema, err)
}
