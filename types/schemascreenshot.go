package types

import "slices"

type SchemaScreenshotKind string

const (
	// isometric views, named by the rotation of the camera around the y-axis (see maprenderer.IsoRenderOpts)
	SchemaScreenshotKindIso0   SchemaScreenshotKind = "iso_0"
	SchemaScreenshotKindIso90  SchemaScreenshotKind = "iso_90"
	SchemaScreenshotKindIso180 SchemaScreenshotKind = "iso_180"
	SchemaScreenshotKindIso270 SchemaScreenshotKind = "iso_270"
	// top-down map with height shading
	SchemaScreenshotKindMap SchemaScreenshotKind = "map"
)

// all preview kinds in display order, the first one is the default preview
var SchemaScreenshotKinds = []SchemaScreenshotKind{
	SchemaScreenshotKindIso0,
	SchemaScreenshotKindIso90,
	SchemaScreenshotKindIso180,
	SchemaScreenshotKindIso270,
	SchemaScreenshotKindMap,
}

const DefaultSchemaScreenshotKind = SchemaScreenshotKindIso0

func (k SchemaScreenshotKind) IsValid() bool {
	return slices.Contains(SchemaScreenshotKinds, k)
}

// position in the display order
func (k SchemaScreenshotKind) Order() int {
	return slices.Index(SchemaScreenshotKinds, k)
}

// one preview image per schema and kind, a re-render replaces it with a new uid (the uid urls are immutable)
type SchemaScreenshot struct {
	UID       string               `json:"uid" gorm:"primarykey;column:uid"`
	SchemaUID string               `json:"schema_uid" gorm:"column:schema_uid"`
	Kind      SchemaScreenshotKind `json:"kind" gorm:"column:kind"`
	Created   int64                `json:"created" gorm:"column:created"`
	Type      string               `json:"type" gorm:"column:type"`
	Title     string               `json:"title" gorm:"column:title"`
	Data      []byte               `json:"data,omitempty" gorm:"column:data"`
}

func (s *SchemaScreenshot) TableName() string {
	return "schema_screenshot"
}
