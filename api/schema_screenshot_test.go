package api_test

import (
	"blockexchange/testutils"
	"blockexchange/types"
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
)

func pngData(t *testing.T, w, h int) []byte {
	buf := bytes.NewBuffer([]byte{})
	assert.NoError(t, png.Encode(buf, image.NewNRGBA(image.Rect(0, 0, w, h))))
	return buf.Bytes()
}

func TestSchemaScreenshots(t *testing.T) {
	a := NewTestApi(t)
	user := testutils.CreateUser(a.UserRepo, t, nil)
	schema := testutils.CreateSchema(a.SchemaRepo, t, user, nil)
	other := testutils.CreateSchema(a.SchemaRepo, t, user, nil)

	// saved out of display order
	m := testutils.CreateSchemaScreenshot(*a.SchemaScreenshotRepo, t, schema, &types.SchemaScreenshot{
		Kind: types.SchemaScreenshotKindMap, Type: "image/png", Title: "map", Data: pngData(t, 20, 10),
	})
	iso := testutils.CreateSchemaScreenshot(*a.SchemaScreenshotRepo, t, schema, &types.SchemaScreenshot{
		Kind: types.SchemaScreenshotKindIso0, Type: "image/png", Title: "iso", Data: pngData(t, 100, 50),
	})

	get := func(handler http.HandlerFunc, url string, vars map[string]string) *httptest.ResponseRecorder {
		r := mux.SetURLVars(httptest.NewRequest("GET", url, nil), vars)
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}

	// list: metadata in display order
	w := get(a.GetSchemaScreenshots, "http://", map[string]string{"schema_uid": schema.UID})
	assert.Equal(t, 200, w.Code)
	list := []*types.SchemaScreenshot{}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	assert.Equal(t, 2, len(list))
	assert.Equal(t, iso.UID, list[0].UID)
	assert.Equal(t, m.UID, list[1].UID)
	assert.Nil(t, list[0].Data)
	assert.NotContains(t, w.Body.String(), `"data"`)

	// default kind
	w = get(a.GetSchemaScreenshot, "http://", map[string]string{"schema_uid": schema.UID})
	assert.Equal(t, 200, w.Code)
	assert.Equal(t, iso.Data, w.Body.Bytes())

	// by kind, resized
	w = get(a.GetSchemaScreenshot, "http://x?kind=map&width=10&height=10", map[string]string{"schema_uid": schema.UID})
	assert.Equal(t, 200, w.Code)
	img, err := png.Decode(w.Body)
	assert.NoError(t, err)
	assert.Equal(t, 10, img.Bounds().Dx())
	assert.Equal(t, 5, img.Bounds().Dy())

	assert.NotContains(t, w.Header().Get("Cache-Control"), "immutable")

	// versioned with the current uid: immutable, a stale uid isn't
	w = get(a.GetSchemaScreenshot, "http://x?width=10&height=10&v="+iso.UID, map[string]string{"schema_uid": schema.UID})
	assert.Equal(t, 200, w.Code)
	assert.Contains(t, w.Header().Get("Cache-Control"), "immutable")
	w = get(a.GetSchemaScreenshot, "http://x?kind=map&v="+m.UID, map[string]string{"schema_uid": schema.UID})
	assert.Contains(t, w.Header().Get("Cache-Control"), "immutable")
	w = get(a.GetSchemaScreenshot, "http://x?v="+m.UID, map[string]string{"schema_uid": schema.UID})
	assert.NotContains(t, w.Header().Get("Cache-Control"), "immutable")

	w = get(a.GetSchemaScreenshot, "http://x?kind=blah", map[string]string{"schema_uid": schema.UID})
	assert.Equal(t, 400, w.Code)
	w = get(a.GetSchemaScreenshot, "http://x?kind=iso_90", map[string]string{"schema_uid": schema.UID})
	assert.Equal(t, 404, w.Code)

	// by uid: immutable, only below its own schema
	w = get(a.GetScreenshotByID, "http://", map[string]string{"schema_uid": schema.UID, "screenshot_uid": m.UID})
	assert.Equal(t, 200, w.Code)
	assert.Contains(t, w.Header().Get("Cache-Control"), "immutable")
	assert.Equal(t, m.Data, w.Body.Bytes())
	w = get(a.GetScreenshotByID, "http://", map[string]string{"schema_uid": other.UID, "screenshot_uid": m.UID})
	assert.Equal(t, 404, w.Code)

	// replacing a kind gives it a new uid, the old one is gone
	replaced := testutils.CreateSchemaScreenshot(*a.SchemaScreenshotRepo, t, schema, &types.SchemaScreenshot{
		Kind: types.SchemaScreenshotKindMap, Type: "image/png", Title: "map2", Data: pngData(t, 4, 4),
	})
	assert.NotEqual(t, m.UID, replaced.UID)
	w = get(a.GetScreenshotByID, "http://", map[string]string{"schema_uid": schema.UID, "screenshot_uid": m.UID})
	assert.Equal(t, 404, w.Code)
	list, err = a.SchemaScreenshotRepo.GetAllBySchemaUID(schema.UID)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(list))
}
