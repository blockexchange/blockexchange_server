package core

import (
	"blockexchange/parser"
	"blockexchange/types"
	"errors"
	"fmt"
	"strings"
)

// max side length of a new schematic, same as for uploads
const SchemaTemplateMaxSize = 500

var ErrInvalidSchemaTemplateRequest = errors.New("invalid request")

var SchemaTemplates = []*types.SchemaTemplate{
	{
		ID:           "empty",
		Title:        "Empty",
		Description:  "Only air, no game and no mods",
		Dependencies: []*types.SchemaModDependency{},
		Fills:        []*types.SchemaTemplateFill{},
	},
	{
		ID:          "minetest_game_worldedit",
		Title:       "Minetest Game + WorldEdit",
		Description: "Minetest Game with unified_inventory and WorldEdit, the corners are marked with stone",
		Dependencies: []*types.SchemaModDependency{
			{ModType: types.SchemaModDependencyTypeGame, GitURL: "https://github.com/luanti-org/minetest_game", Version: types.SchemaModDependencyDefaultVersion},
			{ModType: types.SchemaModDependencyTypeMod, GitURL: "https://github.com/minetest-mods/unified_inventory", Version: types.SchemaModDependencyDefaultVersion},
			{ModType: types.SchemaModDependencyTypeMod, GitURL: "https://github.com/Uberi/Minetest-WorldEdit", Version: types.SchemaModDependencyDefaultVersion},
		},
		Fills: []*types.SchemaTemplateFill{
			{Kind: types.SchemaTemplateFillCorners, Node: "default:stone"},
		},
	},
}

func GetSchemaTemplate(id string) *types.SchemaTemplate {
	for _, t := range SchemaTemplates {
		if t.ID == id {
			return t
		}
	}
	return nil
}

type templatePos struct{ x, y, z int }

// templateNodes returns the node names by position of all fills, positions without a node are air
func templateNodes(t *types.SchemaTemplate, sx, sy, sz int) (map[templatePos]string, error) {
	nodes := map[templatePos]string{}
	for _, fill := range t.Fills {
		switch fill.Kind {
		case types.SchemaTemplateFillCorners:
			// duplicates (side length 1) end up in the same map entry
			for _, x := range []int{0, sx - 1} {
				for _, y := range []int{0, sy - 1} {
					for _, z := range []int{0, sz - 1} {
						nodes[templatePos{x, y, z}] = fill.Node
					}
				}
			}
		default:
			return nil, fmt.Errorf("unknown fill kind: '%s'", fill.Kind)
		}
	}
	return nodes, nil
}

// GenerateTemplateParts returns the schema parts of a new schematic from the template,
// parts with only air are left out (the empty template has no parts at all)
func GenerateTemplateParts(t *types.SchemaTemplate, sx, sy, sz int) ([]*parser.ParsedSchemaPart, error) {
	nodes, err := templateNodes(t, sx, sy, sz)
	if err != nil {
		return nil, err
	}

	parts := map[templatePos]*parser.ParsedSchemaPart{}
	list := []*parser.ParsedSchemaPart{}
	for pos, nodename := range nodes {
		ppos := templatePos{pos.x / 16, pos.y / 16, pos.z / 16}
		part := parts[ppos]
		if part == nil {
			size := parser.SchemaPartSize{
				X: min(16, sx-ppos.x*16),
				Y: min(16, sy-ppos.y*16),
				Z: min(16, sz-ppos.z*16),
			}
			volume := size.X * size.Y * size.Z
			part = &parser.ParsedSchemaPart{
				// all air (node id 0)
				NodeIDS: make([]int16, volume),
				Param1:  make([]byte, volume),
				Param2:  make([]byte, volume),
				PosX:    ppos.x,
				PosY:    ppos.y,
				PosZ:    ppos.z,
				Meta: &parser.SchemaPartMetadata{
					NodeMapping: map[string]int16{"air": 0},
					Size:        size,
					Metadata: &parser.Metadata{
						Meta: map[string]*parser.MetadataEntry{},
					},
				},
			}
			parts[ppos] = part
			list = append(list, part)
		}

		nodeid, found := part.Meta.NodeMapping[nodename]
		if !found {
			nodeid = int16(len(part.Meta.NodeMapping))
			part.Meta.NodeMapping[nodename] = nodeid
		}
		part.NodeIDS[part.GetIndex(pos.x-ppos.x*16, pos.y-ppos.y*16, pos.z-ppos.z*16)] = nodeid
	}

	return list, nil
}

// CreateSchemaFromTemplate stores a new (incomplete) schema with the nodes and dependencies of the template,
// PostImport() completes it
func (c *Core) CreateSchemaFromTemplate(username string, req *types.SchemaNewRequest) (*types.Schema, error) {
	t := GetSchemaTemplate(req.Template)
	switch {
	case t == nil:
		return nil, fmt.Errorf("%w: unknown template '%s'", ErrInvalidSchemaTemplateRequest, req.Template)
	case !ValidateName(req.Name):
		return nil, fmt.Errorf("%w: invalid schema name", ErrInvalidSchemaTemplateRequest)
	case req.SizeX < 1 || req.SizeY < 1 || req.SizeZ < 1:
		return nil, fmt.Errorf("%w: the size must be at least 1 on every side", ErrInvalidSchemaTemplateRequest)
	case req.SizeX > SchemaTemplateMaxSize || req.SizeY > SchemaTemplateMaxSize || req.SizeZ > SchemaTemplateMaxSize:
		return nil, fmt.Errorf("%w: max side-length of %d nodes exceeded", ErrInvalidSchemaTemplateRequest, SchemaTemplateMaxSize)
	}

	parts, err := GenerateTemplateParts(t, req.SizeX, req.SizeY, req.SizeZ)
	if err != nil {
		return nil, err
	}

	description := strings.TrimSpace(req.Description)
	if description == "" {
		description = fmt.Sprintf("Created from the '%s' template", t.Title)
	}

	schema, err := c.createImportedSchema(&importedSchema{
		Username:    username,
		Schemaname:  req.Name,
		Description: description,
		SizeX:       req.SizeX,
		SizeY:       req.SizeY,
		SizeZ:       req.SizeZ,
		Parts:       parts,
		Modnames:    modnamesFromParts(parts),
	})
	if err != nil {
		return nil, err
	}

	for _, d := range t.Dependencies {
		dep := *d
		dep.UID = ""
		dep.SchemaUID = schema.UID
		err = c.repos.SchemaModDependencyRepo.Create(&dep)
		if err != nil {
			return nil, err
		}
	}

	return schema, nil
}
