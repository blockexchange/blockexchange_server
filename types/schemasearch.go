package types

var OrderDirections = map[string]bool{
	"asc":  true,
	"desc": true,
}

// allowed order columns and their sql expression
var OrderColumns = map[string]string{
	"created": "created",
	"mtime":   "mtime",
	"stars":   "stars",
	"volume":  "(size_x::bigint * size_y * size_z)",
}

type SchemaSearchResponse struct {
	Schema         *Schema  `json:"schema"`
	CollectionName *string  `json:"collection_name"`
	Username       string   `json:"username"`
	Tags           []string `json:"tags"`
	Mods           []string `json:"mods"`
	// has a game dependency: everyone can play it online (luanti wasm client)
	Playable bool `json:"playable"`
	// uid of the default preview (DefaultSchemaScreenshotKind), versions the preview urls, nil without a preview
	PreviewUID *string `json:"preview_uid"`
}

type SchemaSearchRequest struct {
	UserUID        *string `json:"user_uid"`
	SchemaUID      *string `json:"schema_uid"`
	TagUID         *string `json:"tag_uid"`
	TagName        *string `json:"tag_name"`
	SchemaName     *string `json:"schema_name"`
	ModName        *string `json:"mod_name"`
	UserName       *string `json:"user_name"`
	Keywords       *string `json:"keywords"`
	Complete       *bool   `json:"complete"`
	CollectionUID  *string `json:"collection_uid"`
	CollectionName *string `json:"collection_name"`
	WithCollection *bool   `json:"with_collection"`
	OrderDirection *string `json:"order_direction"`
	OrderColumn    *string `json:"order_column"`
	FromMtime      *int64  `json:"from_mtime"`
	UntilMtime     *int64  `json:"until_mtime"`
	// size ranges in nodes (inclusive), negative values are ignored, min and max are swapped if reversed
	// largest dimension of all axes
	MinSize *int `json:"min_size"`
	MaxSize *int `json:"max_size"`
	// longest side of the x/z footprint, independent of the rotation
	MinFootprint *int `json:"min_footprint"`
	MaxFootprint *int `json:"max_footprint"`
	// y size
	MinHeight *int `json:"min_height"`
	MaxHeight *int `json:"max_height"`
	Limit     *int `json:"limit"`
	Offset    *int `json:"offset"`
	// only schematics starred by this user, set server-side from the token (stars are private)
	StarredByUserUID *string `json:"-"`
}
