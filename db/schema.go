package db

import (
	"blockexchange/types"
	"encoding/json"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type SchemaRepository struct {
	g *gorm.DB
}

func (r *SchemaRepository) GetSchemaByUID(uid string) (*types.Schema, error) {
	return FindSingle[types.Schema](r.g.Where("uid = ?", uid))
}

func (r *SchemaRepository) GetSchemaByUserUIDAndName(user_uid string, name string) (*types.Schema, error) {
	return FindSingle[types.Schema](r.g.Where("user_uid = ?", user_uid).Where("name = ?", name))
}

func (r *SchemaRepository) GetSchemaByUsernameAndName(username, schemaname string) (*types.Schema, error) {
	return FindSingle[types.Schema](r.g.Where("user_uid = (select uid from public.user where name = ?)", username).Where("name = ?", schemaname))
}

// GetSchemaMtimes returns the mtimes of the given schemas (uid -> mtime), unknown uids are omitted.
// the schema mtime is the mtime of the latest schemapart change (see SchemaPartRepository.UpdateWithNextMtime)
func (r *SchemaRepository) GetSchemaMtimes(uids []string) (map[string]int64, error) {
	result := map[string]int64{}
	if len(uids) == 0 {
		return result, nil
	}

	rows := []struct {
		UID   string
		Mtime int64
	}{}
	err := r.g.Model(&types.Schema{}).Select("uid", "mtime").Where("uid in ?", uids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.UID] = row.Mtime
	}
	return result, nil
}

func (r *SchemaRepository) CreateSchema(schema *types.Schema) error {
	if schema.UID == "" {
		schema.UID = uuid.NewString()
	}
	return r.g.Create(schema).Error
}

// UpdateSchema updates the fields of the schema, except the mtime:
// it is only changed with SchemaPartRepository.UpdateWithNextMtime, a stale value would break its uniqueness
func (r *SchemaRepository) UpdateSchema(schema *types.Schema) error {
	return r.g.Omit("mtime").Updates(schema).Error
}

// sets the start view of the 3d viewer, nil clears it (UpdateSchema skips nil values), leaves the mtime as is
func (r *SchemaRepository) UpdateViewCamera(uid string, camera *types.SchemaViewCamera) error {
	var value any // sql null
	if camera != nil {
		data, err := json.Marshal(camera)
		if err != nil {
			return err
		}
		value = string(data)
	}
	return r.g.Model(&types.Schema{}).Where("uid = ?", uid).Update("view_camera", value).Error
}

// sets the sky of the 3d viewer, nil clears it (regular sky), leaves the mtime as is
func (r *SchemaRepository) UpdateViewSky(uid string, sky *types.SchemaViewSky) error {
	var value any // sql null
	if sky != nil {
		data, err := json.Marshal(sky)
		if err != nil {
			return err
		}
		value = string(data)
	}
	return r.g.Model(&types.Schema{}).Where("uid = ?", uid).Update("view_sky", value).Error
}

func (r *SchemaRepository) IncrementViews(uid string) error {
	return r.g.Exec("update schema set views = views + 1 where uid = ?", uid).Error
}

func (r *SchemaRepository) IncrementDownloads(uid string) error {
	return r.g.Exec("update schema set downloads = downloads + 1 where uid = ?", uid).Error
}

func (r *SchemaRepository) DeleteSchema(uid string) error {
	return r.g.Delete(types.Schema{UID: uid}).Error
}

func (r *SchemaRepository) DeleteIncompleteSchema(user_uid string, name string) error {
	return r.g.Where("user_uid = ?", user_uid).Where("name = ?", name).Where("complete = ?", false).Delete(types.Schema{}).Error
}

func (r *SchemaRepository) DeleteOldIncompleteSchema(time_before int64) error {
	return r.g.Where("created < ?", time_before).Where("complete = ?", false).Delete(types.Schema{}).Error
}

func (r *SchemaRepository) CalculateStats(uid string) error {
	return r.g.Exec(`
		update schema s
		set total_size = (
			select
			coalesce(sum(length(data)) + sum(length(metadata)), 0)
			from schemapart sp where sp.schema_uid = s.uid
		),
		total_parts = (select count(*) from schemapart sp where sp.schema_uid = s.uid),
		stars = (select count(*) from user_schema_star where schema_uid = s.uid)
		where s.uid = ?;
	`, uid).Error
}

func (r *SchemaRepository) GetTotalSize() (int64, error) {
	var c int64
	return c, r.g.Raw("select coalesce(sum(total_size), 0) as count from schema").Scan(&c).Error
}

// GetSchemasWithOutdatedPreview returns the complete schemas changed after their last preview render,
// with an mtime before the given time (not changed recently), oldest first
func (r *SchemaRepository) GetSchemasWithOutdatedPreview(mtime_before int64, limit int) ([]*types.Schema, error) {
	return FindMulti[types.Schema](r.g.
		Where("complete = true").
		Where("mtime > preview_mtime").
		Where("mtime < ?", mtime_before).
		Order("mtime asc").
		Limit(limit))
}

// SetPreviewMtime stores the schema mtime the previews were rendered from
func (r *SchemaRepository) SetPreviewMtime(uid string, mtime int64) error {
	return r.g.Exec("update schema set preview_mtime = ? where uid = ?", mtime, uid).Error
}
