package api

import (
	"blockexchange/types"
	"bytes"
	"fmt"
	"image/png"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
	"github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/nfnt/resize"
)

// lists the previews of the schema (without image data) in display order, the first one is the default
func (api Api) GetSchemaScreenshots(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	schema_uid := vars["schema_uid"]

	screenshots, err := api.SchemaScreenshotRepo.GetAllBySchemaUID(schema_uid)
	Send(w, screenshots, err)
}

// a re-render creates a new uid: the image of an uid never changes
func (api Api) GetScreenshotByID(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	screenshot, err := api.SchemaScreenshotRepo.GetByUID(vars["screenshot_uid"])
	if SendIfError(w, err) {
		return
	}
	if screenshot == nil || screenshot.SchemaUID != vars["schema_uid"] {
		SendError(w, 404, "no screenshot found")
		return
	}
	w.Header().Set("Content-Type", screenshot.Type)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.WriteHeader(200)
	w.Write(screenshot.Data)
}

// resized previews, keyed by screenshot uid (a re-render invalidates them)
var screenshot_cache = expirable.NewLRU[string, []byte](1000, nil, time.Hour*1)

// returns the preview of the given kind (query param "kind", default: types.DefaultSchemaScreenshotKind),
// optionally resized to fit into "width" x "height".
// with the uid of the current preview in "v" the url is immutable (a re-render gets a new uid)
func (api Api) GetSchemaScreenshot(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	schema_uid := vars["schema_uid"]

	kind := types.DefaultSchemaScreenshotKind
	if r.URL.Query().Get("kind") != "" {
		kind = types.SchemaScreenshotKind(r.URL.Query().Get("kind"))
		if !kind.IsValid() {
			SendError(w, 400, fmt.Sprintf("invalid kind: '%s'", kind))
			return
		}
	}

	screenshot, err := api.SchemaScreenshotRepo.GetBySchemaUIDAndKind(schema_uid, kind)
	if SendIfError(w, err) {
		return
	}
	if screenshot == nil {
		SendError(w, 404, "no screenshot found")
		return
	}

	cache_control := "max-age=1800" // 30 minutes clientside cache
	if r.URL.Query().Get("v") == screenshot.UID {
		cache_control = "public, max-age=31536000, immutable"
	}

	if r.URL.Query().Get("height") != "" {
		height, err := strconv.Atoi(r.URL.Query().Get("height"))
		if err != nil || height < 0 || height > 2048 {
			SendError(w, 400, "invalid height")
			return
		}

		width, err := strconv.Atoi(r.URL.Query().Get("width"))
		if err != nil || width < 0 || width > 2048 {
			SendError(w, 400, "invalid width")
			return
		}

		cache_key := fmt.Sprintf("%s_%d_%d", screenshot.UID, height, width)
		data, ok := screenshot_cache.Get(cache_key)
		if !ok || data == nil {
			img, err := png.Decode(bytes.NewReader(screenshot.Data))
			if SendIfError(w, err) {
				return
			}

			oldWidth := img.Bounds().Max.X
			oldHeight := img.Bounds().Max.Y
			ratio := min(float64(width)/float64(oldWidth), float64(height)/float64(oldHeight))
			newImage := resize.Resize(uint(float64(oldWidth)*ratio), uint(float64(oldHeight)*ratio), img, resize.Bilinear)

			buf := bytes.NewBuffer([]byte{})
			err = png.Encode(buf, newImage)
			if SendIfError(w, err) {
				return
			}
			data = buf.Bytes()
			screenshot_cache.Add(cache_key, data)
		}

		w.Header().Set("Cache-Control", cache_control)
		w.Header().Set("Content-Type", "image/png")
		w.Write(data)
		return
	}

	w.Header().Set("Content-Type", screenshot.Type)
	w.Header().Set("Cache-Control", cache_control)
	w.WriteHeader(200)
	w.Write(screenshot.Data)
}

// renders all previews of the schema again
func (api Api) UpdateSchemaPreview(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	vars := mux.Vars(r)
	schema_uid := vars["schema_uid"]

	schema := api.loadOwnedSchema(w, ctx, schema_uid, true)
	if schema == nil {
		return
	}

	err := api.core.UpdatePreviews(schema)
	Send(w, true, err)
}
