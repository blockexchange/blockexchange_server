package api_test

import (
	"blockexchange/api"
	"blockexchange/testutils"
	"blockexchange/types"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestSearchSchema(t *testing.T) {
	api := NewTestApi(t)

	// prepare data

	user := testutils.CreateUser(api.UserRepo, t, &types.User{})
	schema := types.Schema{
		UserUID: user.UID,
		Mtime:   time.Now().UnixMilli(),
		Created: time.Now().UnixMilli(),
	}
	err := api.SchemaRepo.CreateSchema(&schema)
	api.SchemaModRepo.CreateSchemaMod(&types.SchemaMod{
		SchemaUID: schema.UID,
		ModName:   "default",
	})

	assert.NoError(t, err)

	// search directly

	data, err := json.Marshal(&types.SchemaSearchRequest{
		UserName:   &user.Name,
		SchemaName: &schema.Name,
	})
	assert.NoError(t, err)

	r := httptest.NewRequest("POST", "http://", bytes.NewBuffer(data))
	w := httptest.NewRecorder()

	api.SearchSchema(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)

	search_result := []*types.SchemaSearchResponse{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &search_result))
	assert.Equal(t, 1, len(search_result))
	assert.Equal(t, schema.UID, search_result[0].Schema.UID)
	assert.Equal(t, 0, search_result[0].Schema.Stars)
	assert.Equal(t, 1, len(search_result[0].Mods))
	assert.Equal(t, "default", search_result[0].Mods[0])
	assert.False(t, search_result[0].Playable)
	assert.Nil(t, search_result[0].PreviewUID)

	// playable with a game dependency (mods alone aren't enough)
	search := func() *types.SchemaSearchResponse {
		w := httptest.NewRecorder()
		api.SearchSchema(w, httptest.NewRequest("POST", "http://", bytes.NewBuffer(data)))
		assert.Equal(t, 200, w.Result().StatusCode)
		list := []*types.SchemaSearchResponse{}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
		assert.Equal(t, 1, len(list))
		return list[0]
	}
	assert.NoError(t, api.SchemaModDependencyRepo.Create(&types.SchemaModDependency{
		SchemaUID: schema.UID, ModType: types.SchemaModDependencyTypeMod, GitURL: "https://github.com/mt-mods/promise",
	}))
	assert.False(t, search().Playable)
	assert.NoError(t, api.SchemaModDependencyRepo.Create(&types.SchemaModDependency{
		SchemaUID: schema.UID, ModType: types.SchemaModDependencyTypeGame, GitURL: "https://github.com/luanti-org/minetest_game",
	}))
	assert.True(t, search().Playable)

	// uid of the default preview, other kinds don't count
	testutils.CreateSchemaScreenshot(*api.SchemaScreenshotRepo, t, &schema, &types.SchemaScreenshot{Kind: types.SchemaScreenshotKindMap, Type: "image/png", Data: pngData(t, 4, 4)})
	assert.Nil(t, search().PreviewUID)
	preview := testutils.CreateSchemaScreenshot(*api.SchemaScreenshotRepo, t, &schema, &types.SchemaScreenshot{Type: "image/png", Data: pngData(t, 4, 4)})
	assert.Equal(t, preview.UID, *search().PreviewUID)
}

func TestSearchStarredSchema(t *testing.T) {
	a := NewTestApi(t)

	owner := testutils.CreateUser(a.UserRepo, t, &types.User{})
	starrer := testutils.CreateUser(a.UserRepo, t, &types.User{})
	other := testutils.CreateUser(a.UserRepo, t, &types.User{})

	starred := types.Schema{UserUID: owner.UID, Mtime: time.Now().UnixMilli(), Created: time.Now().UnixMilli(), Complete: true}
	assert.NoError(t, a.SchemaRepo.CreateSchema(&starred))
	unstarred := types.Schema{UserUID: owner.UID, Mtime: time.Now().UnixMilli(), Created: time.Now().UnixMilli(), Complete: true}
	assert.NoError(t, a.SchemaRepo.CreateSchema(&unstarred))

	assert.NoError(t, a.SchemaStarRepo.Create(&types.SchemaStar{SchemaUID: starred.UID, UserUID: starrer.UID}))

	search := func(user *types.User) []*types.SchemaSearchResponse {
		r := httptest.NewRequest("POST", "http://", bytes.NewBufferString(`{"user_uid":"`+owner.UID+`"}`))
		w := httptest.NewRecorder()
		a.SearchStarredSchema(w, r, &api.SecureContext{Claims: &types.Claims{Username: user.Name, UserUID: user.UID}})
		assert.Equal(t, 200, w.Result().StatusCode)
		list := []*types.SchemaSearchResponse{}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
		return list
	}

	count := func(user *types.User) int64 {
		r := httptest.NewRequest("POST", "http://", bytes.NewBufferString(`{}`))
		w := httptest.NewRecorder()
		a.CountStarredSchema(w, r, &api.SecureContext{Claims: &types.Claims{Username: user.Name, UserUID: user.UID}})
		assert.Equal(t, 200, w.Result().StatusCode)
		var c int64
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &c))
		return c
	}

	list := search(starrer)
	assert.Equal(t, 1, len(list))
	assert.Equal(t, starred.UID, list[0].Schema.UID)
	assert.Equal(t, int64(1), count(starrer))

	// other users only see their own (empty) stars
	assert.Equal(t, 0, len(search(other)))
	assert.Equal(t, int64(0), count(other))

	// the star filter can't be injected through the public search endpoint
	r := httptest.NewRequest("POST", "http://", bytes.NewBufferString(`{"user_uid":"`+owner.UID+`","starred_by_user_uid":"`+starrer.UID+`","StarredByUserUID":"`+starrer.UID+`"}`))
	w := httptest.NewRecorder()
	a.SearchSchema(w, r)
	assert.Equal(t, 200, w.Result().StatusCode)
	public_list := []*types.SchemaSearchResponse{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &public_list))
	assert.Equal(t, 2, len(public_list))
}

func TestSearchSchemaSize(t *testing.T) {
	a := NewTestApi(t)
	user := testutils.CreateUser(a.UserRepo, t, &types.User{})

	create := func(name string, x, y, z int) *types.Schema {
		s := &types.Schema{UserUID: user.UID, Name: name, SizeX: x, SizeY: y, SizeZ: z, Mtime: time.Now().UnixMilli(), Created: time.Now().UnixMilli()}
		assert.NoError(t, a.SchemaRepo.CreateSchema(s))
		return s
	}
	small := create("small", 10, 5, 10)
	wide := create("wide", 40, 10, 20) // rotated footprint: longest side 40
	tower := create("tower", 8, 100, 8)

	// returns the names of the matching schematics (in the requested order) and checks the count
	search := func(body string) []string {
		body = `{"user_uid":"` + user.UID + `",` + body + `}`
		w := httptest.NewRecorder()
		a.SearchSchema(w, httptest.NewRequest("POST", "http://", bytes.NewBufferString(body)))
		assert.Equal(t, 200, w.Result().StatusCode)
		list := []*types.SchemaSearchResponse{}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))

		w = httptest.NewRecorder()
		a.CountSchema(w, httptest.NewRequest("POST", "http://", bytes.NewBufferString(body)))
		assert.Equal(t, 200, w.Result().StatusCode)
		var c int64
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &c))
		assert.Equal(t, int64(len(list)), c)

		names := []string{}
		for _, e := range list {
			names = append(names, e.Schema.Name)
		}
		return names
	}

	// footprint uses the longest x/z side, so a 40x20 build fits a max of 40 in any rotation
	assert.ElementsMatch(t, []string{small.Name, wide.Name, tower.Name}, search(`"max_footprint":40`))
	assert.ElementsMatch(t, []string{small.Name, tower.Name}, search(`"max_footprint":39`))
	assert.ElementsMatch(t, []string{wide.Name}, search(`"min_footprint":20`))

	// height
	assert.ElementsMatch(t, []string{tower.Name}, search(`"min_height":50`))
	assert.ElementsMatch(t, []string{small.Name, wide.Name}, search(`"max_height":10`))

	// largest dimension of all axes
	assert.ElementsMatch(t, []string{small.Name}, search(`"max_size":16`))
	assert.ElementsMatch(t, []string{wide.Name}, search(`"min_size":17,"max_size":64`))
	assert.ElementsMatch(t, []string{tower.Name}, search(`"min_size":65`))

	// reversed ranges are swapped, negative bounds ignored
	assert.ElementsMatch(t, []string{wide.Name}, search(`"min_size":64,"max_size":17`))
	assert.ElementsMatch(t, []string{small.Name, wide.Name, tower.Name}, search(`"min_size":-5,"max_height":-1`))

	// combined filters
	assert.ElementsMatch(t, []string{small.Name}, search(`"max_footprint":32,"max_height":10`))

	// order by volume: small 500, tower 6400, wide 8000
	assert.Equal(t, []string{small.Name, tower.Name, wide.Name}, search(`"order_column":"volume","order_direction":"asc"`))
	assert.Equal(t, []string{wide.Name, tower.Name, small.Name}, search(`"order_column":"volume","order_direction":"desc"`))
}
