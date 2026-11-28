package api

import (
	"blockexchange/core"
	"blockexchange/types"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

func (api Api) GetSchema(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	schema_uid := vars["schema_uid"]

	schema, err := api.SchemaRepo.GetSchemaByUID(schema_uid)
	if SendIfError(w, err) {
		return
	}
	if schema == nil {
		SendError(w, http.StatusNotFound, "schema not found")
		return
	}

	if r.URL.Query().Get("download") == "true" {
		err = api.incrementDownloadStats(schema_uid, r)
		if SendIfError(w, err) {
			return
		}
	}

	// increment view stats
	api.incrementViewStats(schema.UID, r)

	SendJson(w, schema)
}

const maxSchemaMtimesBatchSize = 1000

// GetSchemaMtimes returns the mtimes of multiple schemas, used by clients to poll synced schemas for changes
// request: json array of schema uids, response: json object uid -> mtime (unknown uids are omitted)
func (api Api) GetSchemaMtimes(w http.ResponseWriter, r *http.Request) {
	uids := []string{}
	err := json.NewDecoder(r.Body).Decode(&uids)
	if err != nil {
		SendError(w, http.StatusBadRequest, fmt.Sprintf("json error: %s", err.Error()))
		return
	}
	if len(uids) > maxSchemaMtimesBatchSize {
		SendError(w, http.StatusBadRequest, fmt.Sprintf("too many uids: %d, max: %d", len(uids), maxSchemaMtimesBatchSize))
		return
	}
	for _, uid := range uids {
		if uuid.Validate(uid) != nil {
			SendError(w, http.StatusBadRequest, fmt.Sprintf("invalid uid: '%s'", uid))
			return
		}
	}

	mtimes, err := api.SchemaRepo.GetSchemaMtimes(uids)
	Send(w, mtimes, err)
}

func (api Api) CreateSchema(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	logrus.WithFields(logrus.Fields{
		"body": r.Body,
	}).Trace("POST /api/schema")
	if !ctx.CheckPermission(w, types.JWTPermissionUpload) {
		return
	}
	schema := types.Schema{}
	err := json.NewDecoder(r.Body).Decode(&schema)
	if SendIfError(w, err) {
		return
	}

	if !core.ValidateName(schema.Name) {
		SendError(w, 400, "Invalid schema name")
		return
	}

	MAX_SIZE := 500
	if schema.SizeX > MAX_SIZE || schema.SizeY > MAX_SIZE || schema.SizeZ > MAX_SIZE {
		SendError(w, 400, fmt.Sprintf("Max side-length of %d nodes exceeded", MAX_SIZE))
		return
	}

	// remove incomplete schema with same name if it exists
	err = api.SchemaRepo.DeleteIncompleteSchema(ctx.Claims.UserUID, schema.Name)
	if SendIfError(w, err) {
		return
	}

	existing_schema, err := api.SchemaRepo.GetSchemaByUserUIDAndName(ctx.Claims.UserUID, schema.Name)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("error checking existing name: '%s'", err.Error()))
		return
	}
	if existing_schema != nil {
		SendError(w, 500, "schema with that name already exists")
		return
	}

	schema.UserUID = ctx.Claims.UserUID
	schema.Created = time.Now().UnixMilli()

	err = api.SchemaRepo.CreateSchema(&schema)
	if SendIfError(w, err) {
		return
	}

	SendJson(w, schema)
}

func (api Api) UpdateSchema(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	logrus.WithFields(logrus.Fields{
		"body": r.Body,
	}).Trace("PUT /api/schema")

	if !ctx.CheckPermission(w, types.JWTPermissionManagement) {
		return
	}

	updated_schema := types.Schema{}
	err := json.NewDecoder(r.Body).Decode(&updated_schema)
	if SendIfError(w, err) {
		return
	}

	// fetch saved schema and check permissions
	schema := api.loadOwnedSchema(w, ctx, updated_schema.UID, true)
	if schema == nil {
		return
	}

	// check name
	if !core.ValidateName(updated_schema.Name) {
		SendErrorResponse(w, http.StatusBadRequest, &types.SchemaUpdateError{
			NameInvalid: true,
		})
		return
	}

	// check if the name already exists
	existing_schema, err := api.SchemaRepo.GetSchemaByUserUIDAndName(schema.UserUID, updated_schema.Name)
	if SendIfError(w, err) {
		return
	}
	if existing_schema != nil && existing_schema.UID != schema.UID {
		// another schema with the same name already exists
		SendErrorResponse(w, http.StatusBadRequest, &types.SchemaUpdateError{
			NameTaken: true,
		})
		return
	}

	// apply modifiable fields
	schema.Name = updated_schema.Name
	schema.License = updated_schema.License
	schema.Description = updated_schema.Description
	schema.ShortDescription = updated_schema.ShortDescription
	schema.CDBCollection = updated_schema.CDBCollection
	schema.CollectionUID = updated_schema.CollectionUID

	err = api.SchemaRepo.UpdateSchema(schema)
	if SendIfError(w, err) {
		return
	}

	SendJson(w, schema)
}

func (api Api) UpdateSchemaInfo(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	vars := mux.Vars(r)
	schema_uid := vars["schema_uid"]

	schema := api.loadOwnedSchema(w, ctx, schema_uid, true)
	if schema == nil {
		return
	}

	var err error
	notify_feed := false
	if !schema.Complete {
		// initial upload, complete schema
		schema.Complete = true
		schema.Created = time.Now().UnixMilli()
		// set notify
		notify_feed = true

		err = api.SchemaRepo.UpdateSchema(schema)
		if err != nil {
			SendError(w, 500, fmt.Sprintf("UpdateSchema: %s", err))
			return
		}

		// update screenshot
		_, err := api.core.UpdatePreview(schema)
		if err != nil {
			SendError(w, 500, fmt.Sprintf("UpdatePreview: %s", err))
			return
		}

	}

	// let the database calculate the size/count stats
	err = api.SchemaRepo.CalculateStats(schema.UID)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("CalculateStats: %s", err))
		return
	}

	// retrieve updated schema data from the db (size, count)
	schema, err = api.SchemaRepo.GetSchemaByUID(schema.UID)
	if err != nil {
		SendError(w, 500, fmt.Sprintf("GetBySchemaID: %s", err))
		return
	}

	// process notifications
	if notify_feed {
		user, err := api.UserRepo.GetUserByUID(schema.UserUID)
		if err != nil {
			SendError(w, 500, fmt.Sprintf("GetUserById: %s", err))
			return
		}

		go core.UpdateSchemaFeed(schema, user)
	}

	Send(w, schema, nil)
}

func (api Api) DeleteSchema(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	logrus.WithFields(logrus.Fields{
		"body": r.Body,
	}).Trace("DELETE /api/schema")

	if !ctx.CheckPermission(w, types.JWTPermissionManagement) {
		return
	}

	// fetch schema
	vars := mux.Vars(r)
	schema_uid := vars["schema_uid"]

	schema := api.loadOwnedSchema(w, ctx, schema_uid, true)
	if schema == nil {
		return
	}

	err := api.SchemaRepo.DeleteSchema(schema.UID)
	Send(w, true, err)
}
