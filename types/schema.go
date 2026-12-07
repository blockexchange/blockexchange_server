package types

import (
	"encoding/json"
	"fmt"
	"math"
)

type SchemaUpdateError struct {
	NameTaken   bool `json:"name_taken"`
	NameInvalid bool `json:"name_invalid"`
}

// used for the database and GET requests
type Schema struct {
	UID              string  `json:"uid" gorm:"primarykey;column:uid"`
	Created          int64   `json:"created" gorm:"column:created"`
	Mtime            int64   `json:"mtime" gorm:"column:mtime"`
	UserUID          string  `json:"user_uid" gorm:"column:user_uid"`
	CollectionUID    *string `json:"collection_uid" gorm:"column:collection_uid"`
	Name             string  `json:"name" gorm:"column:name"`
	Description      string  `json:"description" gorm:"column:description"`
	ShortDescription string  `json:"short_description" gorm:"column:short_description"`
	CDBCollection    string  `json:"cdb_collection" gorm:"column:cdb_collection"`
	Complete         bool    `json:"complete" gorm:"column:complete"`
	SizeX            int     `json:"size_x" gorm:"column:size_x"`
	SizeY            int     `json:"size_y" gorm:"column:size_y"`
	SizeZ            int     `json:"size_z" gorm:"column:size_z"`
	TotalSize        int     `json:"total_size" gorm:"column:total_size"`
	TotalParts       int     `json:"total_parts" gorm:"column:total_parts"`
	Downloads        int     `json:"downloads" gorm:"column:downloads"`
	Views            int     `json:"views" gorm:"column:views"`
	License          string  `json:"license" gorm:"column:license"`
	Stars            int     `json:"stars" gorm:"column:stars"`
	// start view of the 3d viewer, nil: viewer default
	ViewCamera *SchemaViewCamera `json:"view_camera" gorm:"column:view_camera;serializer:json"`
	// sky of the 3d viewer, nil: regular sky (follows the time of day)
	ViewSky *SchemaViewSky `json:"view_sky" gorm:"column:view_sky;serializer:json"`
}

type Vector3 struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// camera position and the point it looks at, in node coordinates relative to the schema origin
type SchemaViewCamera struct {
	Position Vector3 `json:"position"`
	Target   Vector3 `json:"target"`
}

// sky of the 3d viewer in the format of player:set_sky (same shape as the SkyParameters of the luanti-viewer)
// stored as {type:"plain", base_color} or {type:"skybox", skybox_uid}, a skybox is returned with the
// base_color, textures and name of the referenced preset
type SchemaViewSky struct {
	// "regular", "plain" or "skybox"
	Type string `json:"type"`
	// "#rrggbb", sky color of "plain", fog color of "skybox" (resolved from the preset)
	BaseColor string `json:"base_color,omitempty"`
	// six texture strings for "skybox": Y+, Y-, X+, X-, Z-, Z+ (resolved from the preset)
	Textures []string `json:"textures,omitempty"`
	// uid of the skybox preset for "skybox"
	SkyboxUID string `json:"skybox_uid,omitempty"`
	// name of the skybox preset (resolved, not stored)
	Name string `json:"name,omitempty"`
}

// fills in the fields of the given preset (nil: the preset is gone, the regular sky applies)
func (s *SchemaViewSky) Resolve(k *Skybox) *SchemaViewSky {
	if s == nil || s.Type != "skybox" {
		return s
	}
	if k == nil {
		return nil
	}
	return &SchemaViewSky{
		Type:      "skybox",
		SkyboxUID: k.UID,
		BaseColor: k.BaseColor,
		Textures:  k.Textures,
		Name:      k.Name,
	}
}

// checks that the position (node coordinates relative to the schema origin) is a finite value
// inside the schema area, extended on every side by the largest schema dimension plus margin
func (s *Schema) CheckPosition(name string, v Vector3, margin int) error {
	m := float64(max(s.SizeX, s.SizeY, s.SizeZ) + margin)
	for _, c := range []struct {
		axis  string
		value float64
		size  int
	}{{"x", v.X, s.SizeX}, {"y", v.Y, s.SizeY}, {"z", v.Z, s.SizeZ}} {
		if math.IsNaN(c.value) || math.IsInf(c.value, 0) {
			return fmt.Errorf("%s.%s is not a number", name, c.axis)
		}
		if c.value < -m || c.value > float64(c.size)+m {
			return fmt.Errorf("%s.%s is out of range", name, c.axis)
		}
	}
	return nil
}

func (s *Schema) TableName() string {
	return "schema"
}

func (s *Schema) UnmarshalJSON(data []byte) error {
	m := make(map[string]any)
	err := json.Unmarshal(data, &m)
	if err != nil {
		return err
	}

	s.UID = getString(m["uid"])
	s.Created = getInt64(m["created"])
	s.Mtime = getInt64(m["mtime"])
	s.UserUID = getString(m["user_uid"])
	s.Name = getString(m["name"])
	s.Description = getString(m["description"])
	s.ShortDescription = getString(m["short_description"])
	s.CDBCollection = getString(m["cdb_collection"])
	cuid := getString(m["collection_uid"])
	if cuid != "" {
		s.CollectionUID = &cuid
	}
	s.License = getString(m["license"])
	s.Complete = getBool(m["complete"])
	s.SizeX = getInt(m["size_x"])
	s.SizeY = getInt(m["size_y"])
	s.SizeZ = getInt(m["size_z"])
	s.TotalSize = getInt(m["total_size"])
	s.TotalParts = getInt(m["total_parts"])
	s.Downloads = getInt(m["downloads"])

	return nil
}
