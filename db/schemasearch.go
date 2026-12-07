package db

import (
	"blockexchange/types"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/lib/pq"
)

type SchemaSearchRepository struct {
	DB *sql.DB
}

var nonAlphanumericRegex = regexp.MustCompile(`[^a-zA-Z0-9 ]+`)

func (r *SchemaSearchRepository) buildWhereQuery(query *strings.Builder, search *types.SchemaSearchRequest, with_order bool) []any {
	query.WriteString(" from schema s where true=true")
	params := []any{}
	i := 1

	// complete flag
	if search.Complete != nil {
		query.WriteString(fmt.Sprintf(" and complete = $%d", i))
		params = append(params, *search.Complete)
		i++
	}

	if search.Keywords != nil {
		query.WriteString(fmt.Sprintf(" and to_tsvector('english', description || ' ' || name) @@ to_tsquery($%d)", i))
		// remove non-alpha/non-numbers
		keywords := nonAlphanumericRegex.ReplaceAllString(*search.Keywords, "")
		// remove double spaces
		keywords = strings.ReplaceAll(keywords, "  ", " ")
		params = append(params, strings.Join(strings.Split(strings.TrimSpace(keywords), " "), "&"))
		i++
	}

	if search.SchemaName != nil {
		query.WriteString(fmt.Sprintf(" and name = $%d", i))
		params = append(params, *search.SchemaName)
		i++
	}

	if search.UserName != nil {
		query.WriteString(fmt.Sprintf(" and user_uid = (select uid from public.user where name = $%d)", i))
		params = append(params, *search.UserName)
		i++
	}

	if search.SchemaUID != nil {
		query.WriteString(fmt.Sprintf(" and uid = $%d", i))
		params = append(params, *search.SchemaUID)
		i++
	}

	if search.ModName != nil {
		query.WriteString(fmt.Sprintf(" and uid in (select schema_uid from schemamod where mod_name = $%d)", i))
		params = append(params, *search.ModName)
		i++
	}

	if search.UserUID != nil {
		query.WriteString(fmt.Sprintf(" and user_uid = $%d", i))
		params = append(params, *search.UserUID)
		i++
	}

	if search.TagUID != nil {
		query.WriteString(fmt.Sprintf(" and uid in (select schema_uid from schematag where tag_uid = $%d)", i))
		params = append(params, *search.TagUID)
		i++
	}

	if search.TagName != nil {
		query.WriteString(fmt.Sprintf(" and uid in (select schema_uid from schematag where tag_uid = (select uid from tag where name = $%d))", i))
		params = append(params, *search.TagName)
		i++
	}

	if search.CollectionUID != nil {
		query.WriteString(fmt.Sprintf(" and collection_uid = $%d", i))
		params = append(params, *search.CollectionUID)
		i++
	}

	if search.CollectionName != nil {
		query.WriteString(fmt.Sprintf(" and collection_uid in (select c.uid from collection c where c.name = $%d)", i))
		params = append(params, *search.CollectionName)
		i++
	}

	if search.StarredByUserUID != nil {
		query.WriteString(fmt.Sprintf(" and uid in (select schema_uid from user_schema_star where user_uid = $%d)", i))
		params = append(params, *search.StarredByUserUID)
		i++
	}

	if search.FromMtime != nil {
		query.WriteString(fmt.Sprintf(" and mtime > $%d", i))
		params = append(params, *search.FromMtime)
		i++
	}

	if search.UntilMtime != nil {
		query.WriteString(fmt.Sprintf(" and mtime < $%d", i))
		params = append(params, *search.UntilMtime)
		i++
	}

	// size ranges, the expressions are constants
	for _, r := range []struct {
		expr     string
		min, max *int
	}{
		{"greatest(size_x, size_y, size_z)", search.MinSize, search.MaxSize},
		{"greatest(size_x, size_z)", search.MinFootprint, search.MaxFootprint},
		{"size_y", search.MinHeight, search.MaxHeight},
	} {
		min, max := sizeRange(r.min, r.max)
		if min != nil {
			query.WriteString(fmt.Sprintf(" and %s >= $%d", r.expr, i))
			params = append(params, *min)
			i++
		}
		if max != nil {
			query.WriteString(fmt.Sprintf(" and %s <= $%d", r.expr, i))
			params = append(params, *max)
			i++
		}
	}

	if search.WithCollection != nil {
		if *search.WithCollection {
			// only schematics with collection
			query.WriteString(" and collection_uid is not null")
		} else {
			// without collection
			query.WriteString(" and collection_uid is null")
		}
	}

	if with_order {
		order_expr := ""
		if search.OrderColumn != nil {
			order_expr = types.OrderColumns[*search.OrderColumn]
		}
		if order_expr != "" && search.OrderDirection != nil && types.OrderDirections[*search.OrderDirection] {
			// column and direction are validated against allow-lists, bind parameters can't be used for identifiers
			// mtime as tie-breaker for a stable paging order
			query.WriteString(fmt.Sprintf(" order by %s %s, mtime desc", order_expr, *search.OrderDirection))
		} else {
			query.WriteString(" order by mtime desc")
		}
	}

	if search.Limit != nil {
		query.WriteString(fmt.Sprintf(" limit $%d", i))
		params = append(params, *search.Limit)
		i++
	}

	if search.Offset != nil {
		query.WriteString(fmt.Sprintf(" offset $%d", i))
		params = append(params, *search.Offset)
		i++
	}

	return params
}

// drops negative bounds and swaps a reversed range
func sizeRange(min, max *int) (*int, *int) {
	if min != nil && *min < 0 {
		min = nil
	}
	if max != nil && *max < 0 {
		max = nil
	}
	if min != nil && max != nil && *min > *max {
		min, max = max, min
	}
	return min, max
}

func (r *SchemaSearchRepository) Count(search *types.SchemaSearchRequest) (int64, error) {
	query := strings.Builder{}
	query.WriteString("select count(*) as count")
	params := r.buildWhereQuery(&query, search, false)
	var c int64
	err := r.DB.QueryRow(query.String(), params...).Scan(&c)
	return c, err
}

func (r *SchemaSearchRepository) Search(search *types.SchemaSearchRequest) ([]*types.SchemaSearchResponse, error) {
	query := strings.Builder{}
	fields := []string{
		"uid",
		"created",
		"mtime",
		"user_uid",
		"collection_uid",
		"name",
		"description",
		"short_description",
		"cdb_collection",
		"complete",
		"size_x", "size_y", "size_z",
		"total_size",
		"total_parts",
		"downloads",
		"views",
		"license",
		"stars",
		"view_camera",
		"view_sky",
		"(select to_jsonb(k) from skybox k where k.uid::text = view_sky->>'skybox_uid')",
		"(select u.name from public.user u where u.uid = user_uid)",
		"(select c.name from collection c where c.uid = collection_uid)",
		"array(select sm.mod_name from schemamod sm where sm.schema_uid = uid)::text[]",
		"array(select t.name from schematag st join tag t on t.uid = st.tag_uid  where st.schema_uid = s.uid)",
		"exists(select 1 from schema_mod_dependency d where d.schema_uid = s.uid and d.mod_type = 'game')",
		fmt.Sprintf("(select ss.uid::text from schema_screenshot ss where ss.schema_uid = s.uid and ss.kind = '%s')", types.DefaultSchemaScreenshotKind),
	}
	query.WriteString(fmt.Sprintf("select %s", strings.Join(fields, ",")))
	params := r.buildWhereQuery(&query, search, true)
	list := []*types.SchemaSearchResponse{}

	rows, err := r.DB.Query(query.String(), params...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		e := &types.SchemaSearchResponse{
			Schema: &types.Schema{},
			Tags:   []string{},
			Mods:   []string{},
		}
		var view_camera, view_sky, skybox []byte // jsonb, nil if null
		err = rows.Scan(
			&e.Schema.UID,
			&e.Schema.Created,
			&e.Schema.Mtime,
			&e.Schema.UserUID,
			&e.Schema.CollectionUID,
			&e.Schema.Name,
			&e.Schema.Description,
			&e.Schema.ShortDescription,
			&e.Schema.CDBCollection,
			&e.Schema.Complete,
			&e.Schema.SizeX, &e.Schema.SizeY, &e.Schema.SizeZ,
			&e.Schema.TotalSize,
			&e.Schema.TotalParts,
			&e.Schema.Downloads,
			&e.Schema.Views,
			&e.Schema.License,
			&e.Schema.Stars,
			&view_camera,
			&view_sky,
			&skybox,
			&e.Username,
			&e.CollectionName,
			pq.Array(&e.Mods),
			pq.Array(&e.Tags),
			&e.Playable,
			&e.PreviewUID,
		)

		if err != nil {
			return nil, err
		}

		if view_camera != nil {
			e.Schema.ViewCamera = &types.SchemaViewCamera{}
			err = json.Unmarshal(view_camera, e.Schema.ViewCamera)
			if err != nil {
				return nil, fmt.Errorf("invalid view_camera of schema %s: %w", e.Schema.UID, err)
			}
		}

		if view_sky != nil {
			e.Schema.ViewSky = &types.SchemaViewSky{}
			err = json.Unmarshal(view_sky, e.Schema.ViewSky)
			if err != nil {
				return nil, fmt.Errorf("invalid view_sky of schema %s: %w", e.Schema.UID, err)
			}
			// skybox preset, nil if missing (stale reference: regular sky)
			var k *types.Skybox
			if skybox != nil {
				k = &types.Skybox{}
				err = json.Unmarshal(skybox, k)
				if err != nil {
					return nil, fmt.Errorf("invalid skybox of schema %s: %w", e.Schema.UID, err)
				}
			}
			e.Schema.ViewSky = e.Schema.ViewSky.Resolve(k)
		}

		list = append(list, e)
	}

	return list, nil
}
