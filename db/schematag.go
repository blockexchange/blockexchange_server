package db

import (
	"blockexchange/types"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type SchemaTagRepository struct {
	g *gorm.DB
}

func (r *SchemaTagRepository) Create(st *types.SchemaTag) error {
	if st.UID == "" {
		st.UID = uuid.NewString()
	}
	return r.g.Create(st).Error
}

func (r *SchemaTagRepository) Delete(schema_uid string, tag_uid string) error {
	return r.g.Where("schema_uid = ? and tag_uid = ?", schema_uid, tag_uid).Delete(types.SchemaTag{}).Error
}

func (r *SchemaTagRepository) GetBySchemaUID(schema_uid string) ([]*types.SchemaTag, error) {
	return FindMulti[types.SchemaTag](r.g.Where("schema_uid = ?", schema_uid))
}
