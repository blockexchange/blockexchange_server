package api_test

import (
	"blockexchange/api"
	"blockexchange/db"
	"blockexchange/testutils"
	"blockexchange/types"
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

// saves a schemapart with the next schema mtime (like the schemapart upload)
func saveSchemaPart(t *testing.T, api *api.Api, schema *types.Schema) int64 {
	var mtime int64
	err := api.SchemaPartRepo.UpdateWithNextMtime(schema.UID, func(repo *db.SchemaPartRepository, m int64) error {
		mtime = m
		return repo.CreateOrUpdateSchemaPart(&types.SchemaPart{
			SchemaUID: schema.UID, Mtime: m, Data: []byte{0x01}, MetaData: []byte{0x02},
		})
	})
	assert.NoError(t, err)
	return mtime
}

func longPollSchemaMtimes(t *testing.T, a *api.Api, wait string, known map[string]int64) (*httptest.ResponseRecorder, map[string]int64, time.Duration) {
	w, r := testutils.CreatePOSTRequest(t, nil, known)
	r.URL.RawQuery = "wait=" + wait
	start := time.Now()
	a.GetSchemaMtimes(w, r)
	elapsed := time.Since(start)
	mtimes := map[string]int64{}
	if w.Result().StatusCode == 200 {
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &mtimes))
	}
	return w, mtimes, elapsed
}

func TestGetSchemaMtimesLongPoll(t *testing.T) {
	a := NewTestApi(t)
	user := testutils.CreateUser(a.UserRepo, t, nil)
	schema1 := testutils.CreateSchema(a.SchemaRepo, t, user, &types.Schema{
		UID: uuid.NewString(), Name: testutils.CreateName(10), Mtime: 1000,
	})
	schema2 := testutils.CreateSchema(a.SchemaRepo, t, user, &types.Schema{
		UID: uuid.NewString(), Name: testutils.CreateName(10), Mtime: 2000,
	})
	unknown := uuid.NewString()

	// object request without wait: plain response
	w, mtimes, _ := longPollSchemaMtimes(t, a, "", map[string]int64{schema1.UID: 1000})
	assert.Equal(t, 200, w.Result().StatusCode)
	assert.Equal(t, map[string]int64{schema1.UID: 1000}, mtimes)

	// outdated known mtime: responds right away
	w, mtimes, elapsed := longPollSchemaMtimes(t, a, "10", map[string]int64{schema1.UID: 999, schema2.UID: 2000})
	assert.Equal(t, 200, w.Result().StatusCode)
	assert.Equal(t, map[string]int64{schema1.UID: 1000, schema2.UID: 2000}, mtimes)
	assert.Less(t, elapsed, time.Second)

	// deleted (unknown) schema with a known mtime: responds right away
	_, mtimes, elapsed = longPollSchemaMtimes(t, a, "10", map[string]int64{unknown: 1234})
	assert.Equal(t, map[string]int64{}, mtimes)
	assert.Less(t, elapsed, time.Second)

	// up to date: waits for the timeout
	_, mtimes, elapsed = longPollSchemaMtimes(t, a, "1", map[string]int64{schema1.UID: 1000, unknown: 0})
	assert.Equal(t, map[string]int64{schema1.UID: 1000}, mtimes)
	assert.GreaterOrEqual(t, elapsed, time.Second)

	// up to date: a change wakes it up
	go func() {
		time.Sleep(300 * time.Millisecond)
		saveSchemaPart(t, a, schema2)
	}()
	_, mtimes, elapsed = longPollSchemaMtimes(t, a, "10", map[string]int64{schema1.UID: 1000, schema2.UID: 2000})
	assert.Equal(t, int64(1000), mtimes[schema1.UID])
	assert.Greater(t, mtimes[schema2.UID], int64(2000))
	assert.GreaterOrEqual(t, elapsed, 300*time.Millisecond)
	assert.Less(t, elapsed, 5*time.Second)

	// invalid wait parameter
	w, _, _ = longPollSchemaMtimes(t, a, "abc", map[string]int64{schema1.UID: 1000})
	assert.Equal(t, 400, w.Result().StatusCode)
	w, _, _ = longPollSchemaMtimes(t, a, "-1", map[string]int64{schema1.UID: 1000})
	assert.Equal(t, 400, w.Result().StatusCode)

	// invalid uid in the object
	w, _, _ = longPollSchemaMtimes(t, a, "1", map[string]int64{"not-a-uuid": 0})
	assert.Equal(t, 400, w.Result().StatusCode)
}

// the changes of a burst arrive in the same response
func TestGetSchemaMtimesLongPollDebounce(t *testing.T) {
	a := NewTestApi(t)
	user := testutils.CreateUser(a.UserRepo, t, nil)
	schema := testutils.CreateSchema(a.SchemaRepo, t, user, nil)
	start_mtime := saveSchemaPart(t, a, schema)

	last_mtime := make(chan int64, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		var mtime int64
		for range 3 {
			mtime = saveSchemaPart(t, a, schema)
			time.Sleep(20 * time.Millisecond)
		}
		last_mtime <- mtime
	}()
	_, mtimes, _ := longPollSchemaMtimes(t, a, "10", map[string]int64{schema.UID: start_mtime})
	assert.Equal(t, <-last_mtime, mtimes[schema.UID])
}

// a client disconnect ends the wait without a response
func TestGetSchemaMtimesLongPollDisconnect(t *testing.T) {
	a := NewTestApi(t)
	user := testutils.CreateUser(a.UserRepo, t, nil)
	schema := testutils.CreateSchema(a.SchemaRepo, t, user, &types.Schema{
		UID: uuid.NewString(), Name: testutils.CreateName(10), Mtime: 1000,
	})

	ctx, cancel := context.WithCancel(context.Background())
	w, r := testutils.CreatePOSTRequest(t, nil, map[string]int64{schema.UID: 1000})
	r = r.WithContext(ctx)
	r.URL.RawQuery = "wait=10"
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	a.GetSchemaMtimes(w, r)
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Equal(t, 0, w.Body.Len())
	assert.Equal(t, 0, a.SchemaChanges.Count())
}

func TestSchemaCreateServerManagedFields(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)
	other := testutils.CreateUser(api.UserRepo, t, nil)
	other_collection := &types.Collection{UserUID: other.UID, Name: testutils.CreateName(10)}
	assert.NoError(t, api.CollectionRepo.CreateCollection(other_collection))
	own_collection := &types.Collection{UserUID: user.UID, Name: testutils.CreateName(10)}
	assert.NoError(t, api.CollectionRepo.CreateCollection(own_collection))

	call := func(schema *types.Schema) *httptest.ResponseRecorder {
		w, r := testutils.CreatePOSTRequest(t, nil, schema)
		loginWithPermissions(t, r, user, uiPermissions...)
		api.Secure(api.CreateSchema)(w, r)
		return w
	}

	// stats, complete flag and uid are ignored
	uid := uuid.NewString()
	w := call(&types.Schema{
		UID:       uid,
		Name:      testutils.CreateName(10),
		SizeX:     16,
		SizeY:     16,
		SizeZ:     16,
		License:   "CC0",
		Complete:  true,
		Downloads: 1000,
		Views:     1000,
		Stars:     1000,
		UserUID:   other.UID,
	})
	assert.Equal(t, 200, w.Result().StatusCode)
	res := &types.Schema{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), res))
	stored, err := api.SchemaRepo.GetSchemaByUID(res.UID)
	assert.NoError(t, err)
	assert.NotEqual(t, uid, stored.UID)
	assert.Equal(t, user.UID, stored.UserUID)
	assert.False(t, stored.Complete)
	assert.Equal(t, 0, stored.Downloads)
	assert.Equal(t, 0, stored.Views)
	assert.Equal(t, 0, stored.Stars)
	assert.Equal(t, "CC0", stored.License)

	// invalid sizes
	for _, size := range []int{0, -1, 501} {
		w = call(&types.Schema{Name: testutils.CreateName(10), SizeX: 16, SizeY: size, SizeZ: 16})
		assert.Equal(t, 400, w.Result().StatusCode, size)
	}

	// collection of another user
	w = call(&types.Schema{Name: testutils.CreateName(10), SizeX: 16, SizeY: 16, SizeZ: 16, CollectionUID: &other_collection.UID})
	assert.Equal(t, 403, w.Result().StatusCode)

	// own collection
	w = call(&types.Schema{Name: testutils.CreateName(10), SizeX: 16, SizeY: 16, SizeZ: 16, CollectionUID: &own_collection.UID})
	assert.Equal(t, 200, w.Result().StatusCode)
}

func TestSchemaUpdateCollectionOwner(t *testing.T) {
	api := NewTestApi(t)
	user := testutils.CreateUser(api.UserRepo, t, nil)
	other := testutils.CreateUser(api.UserRepo, t, nil)
	other_collection := &types.Collection{UserUID: other.UID, Name: testutils.CreateName(10)}
	assert.NoError(t, api.CollectionRepo.CreateCollection(other_collection))
	own_collection := &types.Collection{UserUID: user.UID, Name: testutils.CreateName(10)}
	assert.NoError(t, api.CollectionRepo.CreateCollection(own_collection))
	schema := testutils.CreateSchema(api.SchemaRepo, t, user, &types.Schema{Name: testutils.CreateName(10)})

	call := func(collection_uid *string) *httptest.ResponseRecorder {
		update := *schema
		update.CollectionUID = collection_uid
		w, r := testutils.CreatePOSTRequest(t, map[string]string{"schema_uid": schema.UID}, update)
		loginWithPermissions(t, r, user, uiPermissions...)
		api.Secure(api.UpdateSchema)(w, r)
		return w
	}

	w := call(&other_collection.UID)
	assert.Equal(t, 403, w.Result().StatusCode)
	stored, err := api.SchemaRepo.GetSchemaByUID(schema.UID)
	assert.NoError(t, err)
	assert.Nil(t, stored.CollectionUID)

	missing := uuid.NewString()
	w = call(&missing)
	assert.Equal(t, 400, w.Result().StatusCode)

	w = call(&own_collection.UID)
	assert.Equal(t, 200, w.Result().StatusCode)
	stored, err = api.SchemaRepo.GetSchemaByUID(schema.UID)
	assert.NoError(t, err)
	assert.Equal(t, own_collection.UID, *stored.CollectionUID)
}
