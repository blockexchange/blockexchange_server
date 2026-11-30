package api

import (
	"blockexchange/core"
	"blockexchange/types"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/mux"
)

// packs for the luanti wasm client, see core/wasm_pack.go

// max time to wait for a pack (resolving and cloning)
const wasmPackRequestTimeout = 5 * time.Minute

func sendWasmPackError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, core.ErrWasmPackInvalid):
		SendError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		SendError(w, http.StatusGatewayTimeout, "preparing the pack took too long")
	default:
		// git failures (unreachable repository, unknown commit)
		SendError(w, http.StatusBadGateway, err.Error())
	}
}

// serves a cached pack, the browser revalidates with the etag (304 if unchanged)
func serveWasmPack(w http.ResponseWriter, r *http.Request, pack *core.WasmPack, filename string) {
	f, err := os.Open(pack.Path)
	if err != nil {
		// evicted in the meantime
		SendError(w, http.StatusServiceUnavailable, "pack not available, please retry")
		return
	}
	defer f.Close()

	setWasmPackHeaders(w, pack.ETag, filename)
	http.ServeContent(w, r, filename, pack.ModTime, f)
}

func setWasmPackHeaders(w http.ResponseWriter, etag, filename string) {
	h := w.Header()
	h.Set("Content-Type", "application/zstd")
	h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	h.Set("ETag", etag)
	// the config pack differs per user (token, player state), always revalidate
	h.Set("Cache-Control", "private, no-cache")
}

// the schematic for the luanti wasm client and its dependencies, nil if a response was sent.
// Two modes, decided by the caller (ctx is nil for anonymous requests):
//   - edit (owner or admin, "Edit Online"): any dependencies, logged in with the token, player state saved
//   - play (everyone else, "Play Online"): only with a game dependency, read-only without token and player state
func (api *Api) loadWasmSchema(w http.ResponseWriter, ctx *SecureContext, schema_uid string) (schema *types.Schema, deps []*types.SchemaModDependency, edit bool) {
	schema, err := api.SchemaRepo.GetSchemaByUID(schema_uid)
	if SendIfError(w, err) {
		return nil, nil, false
	}
	if schema == nil {
		SendError(w, http.StatusNotFound, "schema not found")
		return nil, nil, false
	}
	edit = ctx != nil && (schema.UserUID == ctx.Claims.UserUID || ctx.HasPermission(types.JWTPermissionAdmin))

	deps, err = api.SchemaModDependencyRepo.GetBySchemaUID(schema_uid)
	if SendIfError(w, err) {
		return nil, nil, false
	}
	if edit && len(deps) == 0 {
		SendError(w, http.StatusNotFound, "the schematic has no mod dependencies")
		return nil, nil, false
	}
	if !edit && !types.HasGameDependency(deps) {
		SendError(w, http.StatusForbidden, "the schematic can't be played online (no game dependency)")
		return nil, nil, false
	}
	return schema, deps, edit
}

// the game and mods of the schematic, cached and shared between schematics with the same dependencies
func (api *Api) GetWasmPack(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	schema, deps, _ := api.loadWasmSchema(w, ctx, mux.Vars(r)["schema_uid"])
	if schema == nil {
		return
	}

	req_ctx, cancel := context.WithTimeout(r.Context(), wasmPackRequestTimeout)
	defer cancel()
	pack, err := api.core.GetWasmPack(req_ctx, core.WasmPackKindDependencies, deps)
	if err != nil {
		sendWasmPackError(w, err)
		return
	}
	serveWasmPack(w, r, pack, schema.Name+".pack")
}

// the blockexchange mod and its dependencies, without the mods the schematic brings itself
func (api *Api) GetWasmBuiltinPack(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	schema, deps, _ := api.loadWasmSchema(w, ctx, mux.Vars(r)["schema_uid"])
	if schema == nil {
		return
	}

	// usually a cache hit, the client installs the dependency pack first
	req_ctx, cancel := context.WithTimeout(r.Context(), wasmPackRequestTimeout)
	defer cancel()
	deps_pack, err := api.core.GetWasmPack(req_ctx, core.WasmPackKindDependencies, deps)
	if err != nil {
		sendWasmPackError(w, err)
		return
	}
	pack, err := api.core.GetWasmBuiltinPack(req_ctx, deps_pack.Manifest.Mods)
	if err != nil {
		sendWasmPackError(w, err)
		return
	}
	serveWasmPack(w, r, pack, schema.Name+".builtin.pack")
}

// world.mt, map_meta.txt, bx_provision.json and minetest.conf of the schematic, matching the dependency pack.
// Edit mode: with the token and the saved player state of the caller,
// play mode: read-only placement without token, starting at the start view of the 3d viewer (if set)
func (api *Api) GetWasmConfigPack(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	schema, deps, edit := api.loadWasmSchema(w, ctx, mux.Vars(r)["schema_uid"])
	if schema == nil {
		return
	}

	// usually a cache hit, the client installs the dependency pack first
	req_ctx, cancel := context.WithTimeout(r.Context(), wasmPackRequestTimeout)
	defer cancel()
	deps_pack, err := api.core.GetWasmPack(req_ctx, core.WasmPackKindDependencies, deps)
	if err != nil {
		sendWasmPackError(w, err)
		return
	}

	token := ""
	var player *types.WasmPlayerState
	if edit {
		token = ctx.Token
		player, err = api.restorableWasmState(schema, ctx.Claims.UserUID)
		if SendIfError(w, err) {
			return
		}
	} else if schema.ViewCamera != nil {
		// play mode: start at the 3d viewer start view, unless the schematic was resized since
		p := schema.ViewCamera.PlayerState()
		if p.ValidatePositions(schema) == nil {
			player = p
		}
	}
	data, err := api.core.WasmConfigPack(schema.UID, token, deps_pack.Manifest, player)
	if SendIfError(w, err) {
		return
	}
	sum := sha256.Sum256(data)
	setWasmPackHeaders(w, `"config-`+hex.EncodeToString(sum[:])+`"`, schema.Name+".config.pack")
	http.ServeContent(w, r, "config.pack", time.Time{}, bytes.NewReader(data))
}
