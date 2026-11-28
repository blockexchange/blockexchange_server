package api_test

import (
	"blockexchange/testutils"
	"blockexchange/types"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
)

func TestSchemaCreateNoUser(t *testing.T) {
	api := NewTestApi(t)
	schema := &types.Schema{
		UserUID:     uuid.NewString(),
		Name:        "my-schema",
		Description: "something",
		SizeX:       16,
		SizeY:       16,
		SizeZ:       16,
		License:     "CC0",
	}

	data, err := json.Marshal(schema)
	assert.NoError(t, err)
	r := httptest.NewRequest("GET", "http://", bytes.NewBuffer(data))
	w := httptest.NewRecorder()

	api.Secure(api.CreateSchema)(w, r)
	assert.Equal(t, 401, w.Result().StatusCode)
}

func TestSchemaCreateInvalidUser(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, &types.User{})
	schema := &types.Schema{
		UserUID:     uuid.NewString(),
		Name:        "my-schema",
		Description: "something",
		SizeX:       16,
		SizeY:       16,
		SizeZ:       16,
		License:     "CC0",
	}

	data, err := json.Marshal(schema)
	assert.NoError(t, err)
	r := httptest.NewRequest("GET", "http://", bytes.NewBuffer(data))
	w := httptest.NewRecorder()
	Login(t, r, user)

	api.Secure(api.CreateSchema)(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)
}

func TestSchemaCreate(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, &types.User{})
	schema := &types.Schema{
		UserUID:     uuid.NewString(),
		Name:        "my-schema",
		Description: "something",
		SizeX:       16,
		SizeY:       16,
		SizeZ:       16,
		License:     "CC0",
	}

	// create

	data, err := json.Marshal(schema)
	assert.NoError(t, err)
	r := httptest.NewRequest("GET", "http://", bytes.NewBuffer(data))
	w := httptest.NewRecorder()
	Login(t, r, user)

	api.Secure(api.CreateSchema)(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)

	err = json.NewDecoder(w.Body).Decode(&schema)
	assert.NoError(t, err)

	// get by names
	schema2, err := api.SchemaRepo.GetSchemaByUsernameAndName(user.Name, schema.Name)
	assert.NoError(t, err)
	assert.NotNil(t, schema2)
	assert.Equal(t, schema.Description, schema2.Description)
	assert.Equal(t, schema.UID, schema2.UID)
	assert.Equal(t, schema.Created, schema2.Created)

	// update
	schema.Name = "something"

	data, err = json.Marshal(schema)
	assert.NoError(t, err)
	r = httptest.NewRequest("GET", "http://", bytes.NewBuffer(data))
	r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
	w = httptest.NewRecorder()
	Login(t, r, user)

	api.Secure(api.UpdateSchema)(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)

	// update infos
	r = httptest.NewRequest("POST", "http://", nil)
	r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
	w = httptest.NewRecorder()
	Login(t, r, user)

	api.Secure(api.UpdateSchemaInfo)(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)

}

func TestSchemaCreateAndDownload(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, &types.User{})
	schema := &types.Schema{
		UserUID:     uuid.NewString(),
		Name:        "my-schema",
		Description: "something",
		SizeX:       16,
		SizeY:       16,
		SizeZ:       16,
		License:     "CC0",
	}

	// create

	data, err := json.Marshal(schema)
	assert.NoError(t, err)
	r := httptest.NewRequest("GET", "http://", bytes.NewBuffer(data))
	w := httptest.NewRecorder()
	Login(t, r, user)

	api.Secure(api.CreateSchema)(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)

	err = json.NewDecoder(w.Body).Decode(&schema)
	assert.NoError(t, err)

	// get by id
	r = httptest.NewRequest("GET", "http://", nil)
	r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
	w = httptest.NewRecorder()

	api.GetSchema(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)

	schema2 := types.Schema{}
	err = json.NewDecoder(w.Body).Decode(&schema2)
	assert.NoError(t, err)
	assert.Equal(t, schema.Name, schema2.Name)
	assert.Equal(t, schema.Description, schema2.Description)
	assert.Equal(t, schema.Downloads, schema2.Downloads)
	assert.Equal(t, schema.License, schema2.License)
	assert.Equal(t, schema.TotalSize, schema2.TotalSize)

	// download by id

	r = httptest.NewRequest("GET", "http://", nil)
	r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
	q := r.URL.Query()
	q.Add("download", "true")
	r.URL.RawQuery = q.Encode()

	w = httptest.NewRecorder()

	api.GetSchema(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)

	schema2 = types.Schema{}
	err = json.NewDecoder(w.Body).Decode(&schema2)
	assert.NoError(t, err)

	// update

	schema2.Description = "another description"
	data, err = json.Marshal(schema2)
	assert.NoError(t, err)

	r = httptest.NewRequest("GET", "http://", bytes.NewBuffer(data))
	w = httptest.NewRecorder()
	r = mux.SetURLVars(r, map[string]string{"schema_uid": schema.UID})
	Login(t, r, user)

	api.Secure(api.UpdateSchema)(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)

	schema3, err := api.SchemaRepo.GetSchemaByUID(schema2.UID)
	assert.NoError(t, err)
	assert.NotNil(t, schema3)
	assert.Equal(t, schema2.Description, schema3.Description)

}

func TestGetSchemaMtimes(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)
	schema1 := testutils.CreateSchema(api.SchemaRepo, t, user, &types.Schema{
		UID: uuid.NewString(), Name: testutils.CreateName(10), Mtime: 1000,
	})
	schema2 := testutils.CreateSchema(api.SchemaRepo, t, user, &types.Schema{
		UID: uuid.NewString(), Name: testutils.CreateName(10), Mtime: 2000,
	})
	unknown := uuid.NewString()

	w, r := testutils.CreatePOSTRequest(t, nil, []string{schema1.UID, schema2.UID, unknown})
	api.GetSchemaMtimes(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)
	mtimes := map[string]int64{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &mtimes))
	assert.Equal(t, map[string]int64{schema1.UID: 1000, schema2.UID: 2000}, mtimes)

	// empty list
	w, r = testutils.CreatePOSTRequest(t, nil, []string{})
	api.GetSchemaMtimes(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)
	assert.Equal(t, "{}", strings.TrimSpace(w.Body.String()))

	// invalid uid
	w, r = testutils.CreatePOSTRequest(t, nil, []string{schema1.UID, "not-a-uuid"})
	api.GetSchemaMtimes(w, r)
	assert.Equal(t, 400, w.Result().StatusCode)

	// too many uids
	uids := make([]string, 1001)
	for i := range uids {
		uids[i] = uuid.NewString()
	}
	w, r = testutils.CreatePOSTRequest(t, nil, uids)
	api.GetSchemaMtimes(w, r)
	assert.Equal(t, 400, w.Result().StatusCode)
}
