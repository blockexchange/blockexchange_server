package types

import (
	"errors"
	"fmt"
	"math"
	"regexp"
)

// limits of the player state, the request body is limited too (see api.WasmStateMaxBodySize)
const (
	// extra room around the schema for positions, in addition to the largest schema dimension
	WasmStatePositionMargin = 64
	WasmStateMaxLists       = 16
	WasmStateMaxListSize    = 256
	WasmStateMaxItemString  = 64 * 1024
	WasmStateMaxWieldIndex  = 256
	WasmStateMaxMetaKeys    = 64
	WasmStateMaxMetaValue   = 8 * 1024
)

var wasmStateListNameRegex = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
var wasmStateMetaKeyRegex = regexp.MustCompile(`^[A-Za-z0-9_:.\-]{1,64}$`)

// worldedit region markers
type WasmWorldEditState struct {
	Pos1 *Vector3 `json:"pos1,omitempty"`
	Pos2 *Vector3 `json:"pos2,omitempty"`
}

// player state in the luanti wasm client, saved by the blockexchange mod and restored on the next start.
// Positions are node coordinates relative to the schema origin (the provisioned schematic is placed at 0,0,0)
type WasmPlayerState struct {
	// nil: spawn position
	Position *Vector3 `json:"position,omitempty"`
	// radians, player:get_look_horizontal() and player:get_look_vertical()
	Yaw   float64 `json:"yaw"`
	Pitch float64 `json:"pitch"`
	// 1-based hotbar slot, 0: unchanged
	WieldIndex int `json:"wield_index"`
	// list name -> item strings (ItemStack:to_string(), "" for empty slots), nil: unchanged
	Inventory map[string][]string `json:"inventory,omitempty"`
	WorldEdit *WasmWorldEditState `json:"worldedit,omitempty"`
	// player meta key -> value (player:get_meta(), for example "skybox:skybox"), nil: unchanged
	Meta map[string]string `json:"meta,omitempty"`
}

type SchemaWasmState struct {
	SchemaUID string           `json:"schema_uid" gorm:"primarykey;column:schema_uid"`
	UserUID   string           `json:"user_uid" gorm:"primarykey;column:user_uid"`
	State     *WasmPlayerState `json:"state" gorm:"column:state;serializer:json"`
	// unix millis
	Updated int64 `json:"updated" gorm:"column:updated"`
}

func (s *SchemaWasmState) TableName() string {
	return "schema_wasm_state"
}

// checks the positions against the schema area
func (s *WasmPlayerState) ValidatePositions(schema *Schema) error {
	check := func(name string, v *Vector3) error {
		if v == nil {
			return nil
		}
		return schema.CheckPosition(name, *v, WasmStatePositionMargin)
	}
	if err := check("position", s.Position); err != nil {
		return err
	}
	if s.WorldEdit != nil {
		if err := check("worldedit.pos1", s.WorldEdit.Pos1); err != nil {
			return err
		}
		if err := check("worldedit.pos2", s.WorldEdit.Pos2); err != nil {
			return err
		}
	}
	return nil
}

// checks everything except the positions
func (s *WasmPlayerState) ValidateContent() error {
	if math.IsNaN(s.Yaw) || s.Yaw < -2*math.Pi || s.Yaw > 2*math.Pi {
		return errors.New("yaw is out of range")
	}
	if math.IsNaN(s.Pitch) || s.Pitch < -math.Pi || s.Pitch > math.Pi {
		return errors.New("pitch is out of range")
	}
	if s.WieldIndex < 0 || s.WieldIndex > WasmStateMaxWieldIndex {
		return errors.New("wield_index is out of range")
	}
	if len(s.Inventory) > WasmStateMaxLists {
		return fmt.Errorf("too many inventory lists (max %d)", WasmStateMaxLists)
	}
	for name, list := range s.Inventory {
		if !wasmStateListNameRegex.MatchString(name) {
			return fmt.Errorf("invalid inventory list name '%s'", name)
		}
		if len(list) > WasmStateMaxListSize {
			return fmt.Errorf("inventory list '%s' is too large (max %d)", name, WasmStateMaxListSize)
		}
		for _, item := range list {
			if len(item) > WasmStateMaxItemString {
				return fmt.Errorf("item string in inventory list '%s' is too long (max %d)", name, WasmStateMaxItemString)
			}
		}
	}
	if len(s.Meta) > WasmStateMaxMetaKeys {
		return fmt.Errorf("too many meta keys (max %d)", WasmStateMaxMetaKeys)
	}
	for key, value := range s.Meta {
		if !wasmStateMetaKeyRegex.MatchString(key) {
			return fmt.Errorf("invalid meta key '%s'", key)
		}
		if len(value) > WasmStateMaxMetaValue {
			return fmt.Errorf("value of meta key '%s' is too long (max %d)", key, WasmStateMaxMetaValue)
		}
	}
	return nil
}

// the state with the positions removed: for restoring a state whose positions don't fit the schema (anymore)
func (s *WasmPlayerState) WithoutPositions() *WasmPlayerState {
	c := *s
	c.Position = nil
	c.WorldEdit = nil
	return &c
}

// eye height of the player above its position (the feet), luanti default of the player object
const WasmPlayerEyeHeight = 1.625

// the player state to start at the camera (3d viewer start view): the eyes at the camera position, looking at the target.
// Both are engine coordinates relative to the schema origin, same as the player state positions.
// Luanti look angles: yaw 0 faces +z and turns towards -x (core.dir_to_yaw), positive pitch looks down
func (c *SchemaViewCamera) PlayerState() *WasmPlayerState {
	dx := c.Target.X - c.Position.X
	dy := c.Target.Y - c.Position.Y
	dz := c.Target.Z - c.Position.Z
	return &WasmPlayerState{
		Position: &Vector3{X: c.Position.X, Y: c.Position.Y - WasmPlayerEyeHeight, Z: c.Position.Z},
		Yaw:      math.Atan2(-dx, dz),
		Pitch:    math.Atan2(-dy, math.Hypot(dx, dz)),
	}
}
