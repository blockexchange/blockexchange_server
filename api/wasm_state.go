package api

import (
	"blockexchange/types"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/gorilla/mux"
)

// player state of the luanti wasm client (position, inventory, player meta), per schematic and user.
// Saved by the blockexchange mod (with the token of bx_provision.json) and restored through the config pack

// max size of the json body of a saved state
const WasmStateMaxBodySize = 256 * 1024

// the stored state of the calling user, owner or admin
func (api *Api) GetWasmState(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	schema := api.loadOwnedSchema(w, ctx, mux.Vars(r)["schema_uid"], true)
	if schema == nil {
		return
	}
	state, err := api.SchemaWasmStateRepo.Get(schema.UID, ctx.Claims.UserUID)
	if SendIfError(w, err) {
		return
	}
	if state == nil {
		SendError(w, http.StatusNotFound, "no saved state")
		return
	}
	Send(w, state, nil)
}

// creates or replaces the state of the calling user, owner or admin
func (api *Api) SetWasmState(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	schema := api.loadOwnedSchema(w, ctx, mux.Vars(r)["schema_uid"], true)
	if schema == nil {
		return
	}

	player := &types.WasmPlayerState{}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, WasmStateMaxBodySize)).Decode(player)
	if err != nil {
		var too_large *http.MaxBytesError
		if errors.As(err, &too_large) {
			SendError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("state too large (max %d bytes)", WasmStateMaxBodySize))
			return
		}
		SendError(w, http.StatusBadRequest, fmt.Sprintf("json parse error: %s", err.Error()))
		return
	}
	err = player.ValidateContent()
	if err == nil {
		err = player.ValidatePositions(schema)
	}
	if err != nil {
		SendError(w, http.StatusBadRequest, fmt.Sprintf("invalid state: %s", err.Error()))
		return
	}

	state := &types.SchemaWasmState{SchemaUID: schema.UID, UserUID: ctx.Claims.UserUID, State: player}
	err = api.SchemaWasmStateRepo.Set(state)
	Send(w, state, err)
}

// removes the state of the calling user (next start from the spawn with an empty inventory), owner or admin
func (api *Api) DeleteWasmState(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	schema := api.loadOwnedSchema(w, ctx, mux.Vars(r)["schema_uid"], true)
	if schema == nil {
		return
	}
	err := api.SchemaWasmStateRepo.Delete(schema.UID, ctx.Claims.UserUID)
	Send(w, true, err)
}

// the state to restore in the config pack, positions that don't fit the schema (resized since) are left out.
// nil if there is none or it can't be used
func (api *Api) restorableWasmState(schema *types.Schema, user_uid string) (*types.WasmPlayerState, error) {
	state, err := api.SchemaWasmStateRepo.Get(schema.UID, user_uid)
	if err != nil || state == nil || state.State == nil {
		return nil, err
	}
	player := state.State
	if player.ValidateContent() != nil {
		return nil, nil
	}
	if player.ValidatePositions(schema) != nil {
		player = player.WithoutPositions()
	}
	return player, nil
}
