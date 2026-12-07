package types

// skybox preset for the 3d view, managed by admins, referenced by the schematics (SchemaViewSky.SkyboxUID)
type Skybox struct {
	UID         string `json:"uid" gorm:"primarykey;column:uid"`
	Name        string `json:"name" gorm:"column:name"`
	Description string `json:"description" gorm:"column:description"`
	// "#rrggbb", fog color
	BaseColor string `json:"base_color" gorm:"column:base_color"`
	// six texture strings in player:set_sky order: Y+, Y-, X+, X-, Z-, Z+
	Textures []string `json:"textures" gorm:"column:textures;serializer:json"`
	Created  int64    `json:"created" gorm:"column:created"`
}

func (s *Skybox) TableName() string {
	return "skybox"
}
