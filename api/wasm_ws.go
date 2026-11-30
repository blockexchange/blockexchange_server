package api

import (
	"blockexchange/core"
	"errors"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	"github.com/sirupsen/logrus"
)

// the default origin check only allows same-origin connections,
// required because the session cookie authenticates the upgrade request
var wasmUpgrader = websocket.Upgrader{}

// websocket proxy for the luanti wasm client, only to this server (see core.WasmProxy).
// Owner/admin ("Edit Online") or everyone for a schematic with a game dependency ("Play Online"), ctx is nil if anonymous
func (api *Api) WasmWebsocket(w http.ResponseWriter, r *http.Request, ctx *SecureContext) {
	schema_uid := mux.Vars(r)["schema_uid"]

	schema, _, edit := api.loadWasmSchema(w, ctx, schema_uid)
	if schema == nil {
		return
	}

	conn, err := wasmUpgrader.Upgrade(w, r, nil)
	if err != nil {
		// the upgrader already sent an error response
		return
	}

	fields := logrus.Fields{"schema_uid": schema_uid, "edit": edit}
	if ctx != nil {
		fields["user_uid"] = ctx.Claims.UserUID
	}
	log := logrus.WithFields(fields)
	err = api.core.NewWasmProxy().Handle(conn)
	if errors.Is(err, core.ErrWasmProxyNotAllowed) {
		log.WithError(err).Warn("wasm proxy: refused")
	} else if err != nil {
		log.WithError(err).Debug("wasm proxy: connection closed")
	}
}
