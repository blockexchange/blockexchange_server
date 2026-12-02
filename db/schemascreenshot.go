package db

import (
	"blockexchange/types"
	"sort"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SchemaScreenshotRepository struct {
	g *gorm.DB
}

func (r *SchemaScreenshotRepository) GetByUID(uid string) (*types.SchemaScreenshot, error) {
	return FindSingle[types.SchemaScreenshot](r.g.Where(types.SchemaScreenshot{UID: uid}))
}

// GetAllBySchemaUID returns the screenshots of the schema without the image data, in display order
func (r *SchemaScreenshotRepository) GetAllBySchemaUID(schema_uid string) ([]*types.SchemaScreenshot, error) {
	list, err := FindMulti[types.SchemaScreenshot](r.g.
		Select("uid", "schema_uid", "kind", "created", "type", "title").
		Where(types.SchemaScreenshot{SchemaUID: schema_uid}))
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Kind.Order() < list[j].Kind.Order() })
	return list, nil
}

func (r *SchemaScreenshotRepository) GetBySchemaUIDAndKind(schema_uid string, kind types.SchemaScreenshotKind) (*types.SchemaScreenshot, error) {
	return FindSingle[types.SchemaScreenshot](r.g.Where(types.SchemaScreenshot{SchemaUID: schema_uid, Kind: kind}))
}

// Save creates or replaces the screenshot of the schema and kind, the screenshot gets a new uid
func (r *SchemaScreenshotRepository) Save(screenshot *types.SchemaScreenshot) error {
	screenshot.UID = uuid.NewString()
	return r.g.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "schema_uid"}, {Name: "kind"}},
		DoUpdates: clause.AssignmentColumns([]string{"uid", "created", "type", "title", "data"}),
	}).Create(screenshot).Error
}
