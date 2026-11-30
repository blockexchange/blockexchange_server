package core

import (
	"archive/tar"
	"blockexchange/types"
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// static parts of the config pack, completed per request (see wasmMinetestConf and wasmWorldMT)

// client settings: creative building with fly/fast/noclip
//
//go:embed wasm_config/minetest.conf
var wasmPackMinetestConf string

// world settings
//
//go:embed wasm_config/world.mt
var wasmPackWorldMT string

// map settings of the world
//
//go:embed wasm_config/map_meta.txt
var wasmPackMapMeta string

// loading screen textures (BX logo above the progress bar), in their own folder set as texture_path:
// looked up before the base textures of the client (luanti/textures/base/pack)
//
//go:embed wasm_config/textures/*.png
var wasmPackTextures embed.FS

const WasmPackTextureDir = "luanti/textures/bx"

// position of the provisioned schematic in the world
type WasmProvisionPosition struct {
	X int `json:"x"`
	Y int `json:"y"`
	Z int `json:"z"`
}

// bx_provision.json in the world folder: the schematic to place on startup
type WasmProvision struct {
	SchemaUID string                `json:"schema_uid"`
	Position  WasmProvisionPosition `json:"position"`
	// raw jwt of the user that loads the config pack, empty: read-only placement ("Play Online").
	// Left out if empty, the mod treats any string (even "") as token
	Token string `json:"token,omitempty"`
	// the blockexchange mod saves the player state (position, inventory, player meta) periodically, see api/wasm_state.go
	SavePlayerState bool `json:"save_player_state"`
	// saved state of the user, restored after the provisioning, nil: fresh start
	Player *types.WasmPlayerState `json:"player,omitempty"`
}

// world.mt, map_meta.txt, bx_provision.json, minetest.conf and the loading screen textures for the given schematic, user token, dependency pack
// and player state (optional), small and generated per request.
// Without token (empty) the schematic is placed read-only and the player state isn't saved
func (c *Core) WasmConfigPack(schema_uid, token string, deps *WasmPackManifest, player *types.WasmPlayerState) ([]byte, error) {
	buf := bytes.NewBuffer(nil)
	zw, err := zstd.NewWriter(buf)
	if err != nil {
		return nil, err
	}
	tw := tar.NewWriter(zw)
	for _, d := range []string{"luanti", "luanti/worlds", WasmPackWorldDir, "luanti/textures", WasmPackTextureDir} {
		err = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: d + "/", Mode: 0755})
		if err != nil {
			return nil, err
		}
	}

	var spawn *types.Vector3
	if player != nil {
		spawn = player.Position
	}
	err = writeTarFile(tw, WasmPackMinetestConf, []byte(c.wasmMinetestConf(spawn)))
	if err != nil {
		return nil, err
	}
	err = writeTarFile(tw, WasmPackWorldDir+"/world.mt", []byte(wasmWorldMT(deps)))
	if err != nil {
		return nil, err
	}
	err = writeTarFile(tw, WasmPackWorldDir+"/map_meta.txt", []byte(wasmPackMapMeta))
	if err != nil {
		return nil, err
	}
	textures, err := wasmPackTextures.ReadDir("wasm_config/textures")
	if err != nil {
		return nil, err
	}
	for _, e := range textures {
		data, err := wasmPackTextures.ReadFile("wasm_config/textures/" + e.Name())
		if err != nil {
			return nil, err
		}
		err = writeTarFile(tw, WasmPackTextureDir+"/"+e.Name(), data)
		if err != nil {
			return nil, err
		}
	}
	provision, err := json.MarshalIndent(&WasmProvision{SchemaUID: schema_uid, Token: token, SavePlayerState: token != "", Player: player}, "", "\t")
	if err != nil {
		return nil, err
	}
	err = writeTarFile(tw, WasmPackWorldDir+"/bx_provision.json", provision)
	if err != nil {
		return nil, err
	}

	err = tw.Close()
	if err != nil {
		return nil, err
	}
	err = zw.Close()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// client settings, the blockexchange mod talks to this server.
// spawn (optional): the position of the player state, the mod restores it only after the provisioning (which can take a while),
// as static spawnpoint the player joins there right away. The schematic is placed at 0,0,0: relative = absolute coordinates
func (c *Core) wasmMinetestConf(spawn *types.Vector3) string {
	sb := strings.Builder{}
	sb.WriteString(wasmPackMinetestConf)
	fmt.Fprintf(&sb, "texture_path = /%s\n", WasmPackTextureDir)
	if spawn != nil {
		// parentheses: parsed by all luanti versions
		fmt.Fprintf(&sb, "static_spawnpoint = (%s,%s,%s)\n", formatConfFloat(spawn.X), formatConfFloat(spawn.Y), formatConfFloat(spawn.Z))
	}
	if c.cfg.BaseURL != "" {
		fmt.Fprintf(&sb, "blockexchange.url = %s\n", c.cfg.BaseURL)
	}
	return sb.String()
}

// world settings: the game and all mods (worldmods) are always loaded, no load_mod_* entries needed
func wasmWorldMT(deps *WasmPackManifest) string {
	sb := strings.Builder{}
	if deps.GameID != "" {
		// the game in the "game" folder of the world is used regardless of the id
		fmt.Fprintf(&sb, "gameid = %s\n", deps.GameID)
	}
	sb.WriteString(wasmPackWorldMT)
	return sb.String()
}

// shortest representation without exponent (luanti parses the settings with stof)
func formatConfFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
