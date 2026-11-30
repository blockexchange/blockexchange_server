package types

import (
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWasmPlayerStateValidation(t *testing.T) {
	schema := &Schema{SizeX: 20, SizeY: 10, SizeZ: 30}
	valid := func() *WasmPlayerState {
		return &WasmPlayerState{
			Position:   &Vector3{X: -5, Y: 12.5, Z: 31},
			Yaw:        math.Pi,
			Pitch:      -0.5,
			WieldIndex: 8,
			Inventory:  map[string][]string{"main": {"default:stone 99", "", "default:pick_mese 1 1200"}, "craft": {}},
			WorldEdit:  &WasmWorldEditState{Pos1: &Vector3{}, Pos2: &Vector3{X: 19, Y: 9, Z: 29}},
			Meta:       map[string]string{"skybox:skybox": "dark", "hud_flags.x-1": ""},
		}
	}
	assert.NoError(t, valid().ValidateContent())
	assert.NoError(t, valid().ValidatePositions(schema))
	// everything optional
	assert.NoError(t, (&WasmPlayerState{}).ValidateContent())
	assert.NoError(t, (&WasmPlayerState{}).ValidatePositions(schema))

	content := map[string]func(s *WasmPlayerState){
		"yaw":            func(s *WasmPlayerState) { s.Yaw = 7 },
		"yaw nan":        func(s *WasmPlayerState) { s.Yaw = math.NaN() },
		"pitch":          func(s *WasmPlayerState) { s.Pitch = -4 },
		"pitch inf":      func(s *WasmPlayerState) { s.Pitch = math.Inf(1) },
		"wield index":    func(s *WasmPlayerState) { s.WieldIndex = -1 },
		"list name":      func(s *WasmPlayerState) { s.Inventory["Main;x"] = nil },
		"list too large": func(s *WasmPlayerState) { s.Inventory["main"] = make([]string, WasmStateMaxListSize+1) },
		"item too long":  func(s *WasmPlayerState) { s.Inventory["main"][0] = strings.Repeat("x", WasmStateMaxItemString+1) },
		"meta key":       func(s *WasmPlayerState) { s.Meta["bad key;"] = "" },
		"meta key long":  func(s *WasmPlayerState) { s.Meta[strings.Repeat("k", 65)] = "" },
		"meta value":     func(s *WasmPlayerState) { s.Meta["skybox:skybox"] = strings.Repeat("x", WasmStateMaxMetaValue+1) },
		"too many meta keys": func(s *WasmPlayerState) {
			for i := range WasmStateMaxMetaKeys {
				s.Meta[strings.Repeat("m", i+1)] = ""
			}
		},
		"too many lists": func(s *WasmPlayerState) {
			for i := range WasmStateMaxLists {
				s.Inventory[strings.Repeat("l", i+1)] = nil
			}
		},
	}
	for name, change := range content {
		s := valid()
		change(s)
		assert.Error(t, s.ValidateContent(), name)
		assert.NoError(t, s.ValidatePositions(schema), name)
	}

	// margin: 30 + 64
	positions := map[string]func(s *WasmPlayerState){
		"position":  func(s *WasmPlayerState) { s.Position.X = 20 + 95 },
		"nan":       func(s *WasmPlayerState) { s.Position.Y = math.NaN() },
		"pos1":      func(s *WasmPlayerState) { s.WorldEdit.Pos1.Z = -95 },
		"pos2":      func(s *WasmPlayerState) { s.WorldEdit.Pos2.Y = 10 + 95 },
		"small one": func(s *WasmPlayerState) { s.Position = &Vector3{X: 2000} },
	}
	for name, change := range positions {
		s := valid()
		change(s)
		assert.NoError(t, s.ValidateContent(), name)
		assert.Error(t, s.ValidatePositions(schema), name)

		// restorable without the positions, the original is unchanged
		stripped := s.WithoutPositions()
		assert.NoError(t, stripped.ValidatePositions(schema), name)
		assert.Nil(t, stripped.Position)
		assert.Nil(t, stripped.WorldEdit)
		assert.Equal(t, s.Inventory, stripped.Inventory)
		assert.Equal(t, s.Meta, stripped.Meta)
		assert.Error(t, s.ValidatePositions(schema), name)
	}
}

func TestViewCameraPlayerState(t *testing.T) {
	look := func(dx, dy, dz float64) *WasmPlayerState {
		c := &SchemaViewCamera{Position: Vector3{X: 1, Y: 2, Z: 3}, Target: Vector3{X: 1 + dx, Y: 2 + dy, Z: 3 + dz}}
		return c.PlayerState()
	}

	// the eyes at the camera position
	s := look(0, 0, 1)
	assert.Equal(t, &Vector3{X: 1, Y: 2 - WasmPlayerEyeHeight, Z: 3}, s.Position)
	assert.InDelta(t, 0, s.Yaw, 1e-9)
	assert.InDelta(t, 0, s.Pitch, 1e-9)

	// luanti yaw: 0 faces +z, turning towards -x
	assert.InDelta(t, math.Pi/2, look(-1, 0, 0).Yaw, 1e-9)
	assert.InDelta(t, -math.Pi/2, look(1, 0, 0).Yaw, 1e-9)
	assert.InDelta(t, math.Pi, math.Abs(look(0, 0, -1).Yaw), 1e-9)

	// positive pitch looks down
	assert.InDelta(t, math.Pi/4, look(0, -1, 1).Pitch, 1e-9)
	assert.InDelta(t, -math.Pi/4, look(0, 1, 1).Pitch, 1e-9)
	assert.InDelta(t, math.Pi/2, look(0, -1, 0).Pitch, 1e-9)

	// valid player state content
	assert.NoError(t, look(-3, -2, 5).ValidateContent())
}
