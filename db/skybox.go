package db

import (
	"blockexchange/types"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type SkyboxRepository struct {
	g *gorm.DB
}

func (r *SkyboxRepository) GetAll() ([]*types.Skybox, error) {
	return FindMulti[types.Skybox](r.g.Model(types.Skybox{}).Order("name"))
}

func (r *SkyboxRepository) GetByUID(uid string) (*types.Skybox, error) {
	return FindSingle[types.Skybox](r.g.Where(types.Skybox{UID: uid}))
}

func (r *SkyboxRepository) GetByName(name string) (*types.Skybox, error) {
	return FindSingle[types.Skybox](r.g.Where(types.Skybox{Name: name}))
}

func (r *SkyboxRepository) Create(s *types.Skybox) error {
	if s.UID == "" {
		s.UID = uuid.NewString()
	}
	return r.g.Create(s).Error
}

// updates all fields, including zero values (empty description)
func (r *SkyboxRepository) Update(s *types.Skybox) error {
	return r.g.Save(s).Error
}

// removes the preset, the schematics using it go back to the regular sky
func (r *SkyboxRepository) Delete(uid string) error {
	return r.g.Transaction(func(tx *gorm.DB) error {
		err := tx.Exec("update schema set view_sky = null where view_sky->>'skybox_uid' = ?", uid).Error
		if err != nil {
			return err
		}
		return tx.Delete(types.Skybox{UID: uid}).Error
	})
}
