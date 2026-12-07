package api

import (
	"blockexchange/core"
	"blockexchange/metrics"
	"blockexchange/notify"
	"blockexchange/types"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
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

// long polling limits of POST /api/schema/mtimes?wait=<seconds>
var (
	// upper limit of the wait parameter, below the usual reverse proxy timeouts
	MaxSchemaMtimesWait = 30 * time.Second
	// time to collect more changes after the first one (a save uploads many schemaparts in a row)
	SchemaMtimesDebounce = 200 * time.Millisecond
	// waiting requests at the same time, the requests above it are answered without waiting
	MaxSchemaMtimesWaiters = 5000
)

// GetSchemaMtimes returns the mtimes of multiple schemas, used by clients to poll synced schemas for changes.
//
// request: json array of schema uids, or json object uid -> mtime known by the client
// response: json object uid -> mtime (unknown uids are omitted)
//
// With the object request and ?wait=<seconds> the request is a long poll: if all the mtimes match the known ones
// (0 for unknown schemas) it waits for a change of one of the schemas (or the wait time) before responding.
func (api Api) GetSchemaMtimes(w http.ResponseWriter, r *http.Request) {
	var body json.RawMessage
	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		SendError(w, http.StatusBadRequest, fmt.Sprintf("json error: %s", err.Error()))
		return
	}

	// uid -> mtime known by the client (nil: plain request)
	var known map[string]int64
	uids := []string{}
	if len(body) > 0 && body[0] == '{' {
		err = json.Unmarshal(body, &known)
		for uid := range known {
			uids = append(uids, uid)
		}
	} else {
		err = json.Unmarshal(body, &uids)
	}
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

	var wait time.Duration
	if wait_param := r.URL.Query().Get("wait"); wait_param != "" {
		seconds, err := strconv.Atoi(wait_param)
		if err != nil || seconds < 0 {
			SendError(w, http.StatusBadRequest, fmt.Sprintf("invalid wait parameter: '%s'", wait_param))
			return
		}
		wait = min(time.Duration(seconds)*time.Second, MaxSchemaMtimesWait)
	}

	notifier := api.SchemaChanges
	if known == nil || len(uids) == 0 || wait == 0 || notifier == nil || !api.Running.Load() ||
		notifier.Count() >= MaxSchemaMtimesWaiters {
		// plain request (or no waiting possible)
		mtimes, err := api.SchemaRepo.GetSchemaMtimes(uids)
		Send(w, mtimes, err)
		return
	}

	// subscribe before reading the mtimes: a change in between wakes up the wait right away
	changed, cancel := notifier.Subscribe(uids)
	defer cancel()

	mtimes, err := api.SchemaRepo.GetSchemaMtimes(uids)
	if SendIfError(w, err) {
		return
	}
	if mtimesChanged(known, mtimes) {
		SendJson(w, mtimes)
		return
	}

	metrics.SchemaMtimeWaiters.Inc()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-changed:
		// collect the following changes into the same response
		select {
		case <-time.After(SchemaMtimesDebounce):
		case <-r.Context().Done():
		}
	case <-timer.C:
	case <-r.Context().Done():
	}
	metrics.SchemaMtimeWaiters.Dec()

	if r.Context().Err() != nil {
		// client gone
		return
	}

	// the current mtimes, unchanged on a timeout (or a spurious wakeup), the client polls again
	mtimes, err = api.SchemaRepo.GetSchemaMtimes(uids)
	Send(w, mtimes, err)
}

// true if a mtime differs from the known one (missing schemas have mtime 0)
func mtimesChanged(known, mtimes map[string]int64) bool {
	for uid, known_mtime := range known {
		if mtimes[uid] != known_mtime {
			return true
		}
	}
	return false
}

func (api Api) CreateSchema(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	logrus.WithFields(logrus.Fields{
		"body": r.Body,
	}).Trace("POST /api/schema")
	if !ctx.CheckPermission(w, types.JWTPermissionUpload) {
		return
	}
	req := types.Schema{}
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		SendError(w, 400, fmt.Sprintf("json error: %s", err))
		return
	}

	if !core.ValidateName(req.Name) {
		SendError(w, 400, "Invalid schema name")
		return
	}

	MAX_SIZE := 500
	if req.SizeX < 1 || req.SizeY < 1 || req.SizeZ < 1 || req.SizeX > MAX_SIZE || req.SizeY > MAX_SIZE || req.SizeZ > MAX_SIZE {
		SendError(w, 400, fmt.Sprintf("Side-length has to be between 1 and %d nodes", MAX_SIZE))
		return
	}

	if !api.checkCollectionOwner(w, req.CollectionUID, ctx.Claims.UserUID) {
		return
	}

	// only take the fields a client may set, the rest (uid, stats, complete flag, ...) is managed by the server
	schema := types.Schema{
		Name:             req.Name,
		Description:      req.Description,
		ShortDescription: req.ShortDescription,
		License:          req.License,
		CDBCollection:    req.CDBCollection,
		CollectionUID:    req.CollectionUID,
		SizeX:            req.SizeX,
		SizeY:            req.SizeY,
		SizeZ:            req.SizeZ,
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

	// the collection has to belong to the owner of the schema (also if an admin edits it)
	if !api.checkCollectionOwner(w, updated_schema.CollectionUID, schema.UserUID) {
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
		err := api.core.UpdatePreviews(schema)
		if err != nil {
			SendError(w, 500, fmt.Sprintf("UpdatePreviews: %s", err))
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

		notify.SchemaCreated(schema, user.Name)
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
