package api

import (
	"blockexchange/notify"
	"blockexchange/types"
	"net/http"

	"github.com/gorilla/mux"
)

func (api *Api) CountSchemaStars(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	schema_uid := vars["schema_uid"]
	count, err := api.SchemaStarRepo.CountBySchemaUID(schema_uid)
	Send(w, count, err)
}

func (api *Api) GetSchemaStar(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	vars := mux.Vars(r)
	schema_uid := vars["schema_uid"]
	star, err := api.SchemaStarRepo.GetBySchemaAndUserID(schema_uid, ctx.Claims.UserUID)
	Send(w, star, err)
}

func (api *Api) StarSchema(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	vars := mux.Vars(r)
	schema_uid := vars["schema_uid"]

	err := api.SchemaStarRepo.Create(&types.SchemaStar{SchemaUID: schema_uid, UserUID: ctx.Claims.UserUID})
	if SendIfError(w, err) {
		return
	}

	err = api.SchemaRepo.CalculateStats(schema_uid)
	if err == nil {
		api.notifySchemaStarred(schema_uid, ctx.Claims.Username)
	}
	Send(w, true, err)
}

// notifySchemaStarred sends a best-effort notification about the new star, lookup errors are ignored
func (api *Api) notifySchemaStarred(schema_uid, starredBy string) {
	schema, err := api.SchemaRepo.GetSchemaByUID(schema_uid)
	if err != nil || schema == nil {
		return
	}
	owner, err := api.UserRepo.GetUserByUID(schema.UserUID)
	if err != nil || owner == nil {
		return
	}
	notify.SchemaStarred(schema, owner.Name, starredBy)
}

func (api *Api) UnStarSchema(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	vars := mux.Vars(r)
	schema_uid := vars["schema_uid"]

	err := api.SchemaStarRepo.Delete(&types.SchemaStar{SchemaUID: schema_uid, UserUID: ctx.Claims.UserUID})
	if SendIfError(w, err) {
		return
	}

	err = api.SchemaRepo.CalculateStats(schema_uid)
	Send(w, true, err)
}
