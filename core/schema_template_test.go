package core_test

import (
	"blockexchange/core"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSchemaTemplatesValid(t *testing.T) {
	ids := map[string]bool{}
	for _, tmpl := range core.SchemaTemplates {
		assert.False(t, ids[tmpl.ID], "duplicate template id %s", tmpl.ID)
		ids[tmpl.ID] = true
		assert.True(t, core.ValidateName(tmpl.ID))
		assert.NotEmpty(t, tmpl.Title)

		for _, d := range tmpl.Dependencies {
			dep := *d
			assert.NoError(t, dep.NormalizeAndValidate(), "template %s: %s", tmpl.ID, d.GitURL)
		}

		_, err := core.GenerateTemplateParts(tmpl, 20, 20, 20)
		assert.NoError(t, err)
	}
}

func TestGenerateTemplatePartsEmpty(t *testing.T) {
	parts, err := core.GenerateTemplateParts(core.GetSchemaTemplate("empty"), 100, 50, 100)
	assert.NoError(t, err)
	assert.Empty(t, parts)
}

// counts the non-air nodes of the parts by name
func countTemplateNodes(t *testing.T, sx, sy, sz int) (int, map[string]int) {
	parts, err := core.GenerateTemplateParts(core.GetSchemaTemplate("minetest_game_worldedit"), sx, sy, sz)
	assert.NoError(t, err)

	counts := map[string]int{}
	for _, part := range parts {
		size := part.Meta.Size
		assert.Len(t, part.NodeIDS, size.X*size.Y*size.Z)
		assert.Len(t, part.Param1, len(part.NodeIDS))
		assert.Len(t, part.Param2, len(part.NodeIDS))
		// the part fits into the schematic
		assert.LessOrEqual(t, part.PosX*16+size.X, sx)
		assert.LessOrEqual(t, part.PosY*16+size.Y, sy)
		assert.LessOrEqual(t, part.PosZ*16+size.Z, sz)

		names := map[int16]string{}
		for name, id := range part.Meta.NodeMapping {
			names[id] = name
		}
		for _, id := range part.NodeIDS {
			if names[id] != "air" {
				counts[names[id]]++
			}
		}
	}
	return len(parts), counts
}

func TestGenerateTemplatePartsCorners(t *testing.T) {
	// one part per corner, the rest is air and left out
	nparts, counts := countTemplateNodes(t, 100, 40, 70)
	assert.Equal(t, 8, nparts)
	assert.Equal(t, map[string]int{"default:stone": 8}, counts)

	// all corners within a single part
	nparts, counts = countTemplateNodes(t, 10, 10, 10)
	assert.Equal(t, 1, nparts)
	assert.Equal(t, map[string]int{"default:stone": 8}, counts)

	// flat: corners coincide
	_, counts = countTemplateNodes(t, 20, 1, 20)
	assert.Equal(t, map[string]int{"default:stone": 4}, counts)

	_, counts = countTemplateNodes(t, 1, 1, 30)
	assert.Equal(t, map[string]int{"default:stone": 2}, counts)

	_, counts = countTemplateNodes(t, 1, 1, 1)
	assert.Equal(t, map[string]int{"default:stone": 1}, counts)

	// exactly on the part boundary
	nparts, counts = countTemplateNodes(t, 16, 32, 17)
	assert.Equal(t, 4, nparts)
	assert.Equal(t, map[string]int{"default:stone": 8}, counts)
}
