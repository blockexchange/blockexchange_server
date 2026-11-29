package db

import (
	"blockexchange/types"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SchemaWasmStateRepository struct {
	g *gorm.DB
}

// the stored state of the user in the schematic, nil if there is none
func (r *SchemaWasmStateRepository) Get(schema_uid, user_uid string) (*types.SchemaWasmState, error) {
	return FindSingle[types.SchemaWasmState](r.g.Where("schema_uid = ? and user_uid = ?", schema_uid, user_uid))
}

// creates or replaces the state, sets the updated timestamp
func (r *SchemaWasmStateRepository) Set(s *types.SchemaWasmState) error {
	s.Updated = time.Now().UnixMilli()
	return r.g.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "schema_uid"}, {Name: "user_uid"}},
		DoUpdates: clause.AssignmentColumns([]string{"state", "updated"}),
	}).Create(s).Error
}

func (r *SchemaWasmStateRepository) Delete(schema_uid, user_uid string) error {
	return r.g.Where("schema_uid = ? and user_uid = ?", schema_uid, user_uid).Delete(&types.SchemaWasmState{}).Error
}
