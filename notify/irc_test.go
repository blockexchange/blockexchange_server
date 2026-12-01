package notify

import (
	"blockexchange/types"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeIRC(t *testing.T) {
	assert.Equal(t, "a b c", sanitizeIRC("a\rb\nc"))
	assert.Equal(t, "ab", sanitizeIRC("a\x00b"))
	assert.Equal(t, "plain", sanitizeIRC("plain"))
}

func TestDigestLines(t *testing.T) {
	list := []*types.SchemaSearchResponse{{
		Username: "bob",
		Schema:   &types.Schema{Name: "my house", SizeX: 10, SizeY: 5, SizeZ: 8, TotalParts: 120, Views: 42, Downloads: 7, Stars: 3},
	}}

	lines := digestLines(list, 1)
	assert.Equal(t, []string{
		"Daily digest: 1 schematic updated in the last 24h",
		"'my house' by 'bob': 10x5x8, 120 parts, 42 views, 7 downloads, 3 stars - " + baseURL() + "/#/schema/bob/my%20house",
	}, lines)

	lines = digestLines(list, 12)
	assert.Equal(t, "Daily digest: 12 schematics updated in the last 24h, latest 1:", lines[0])
}
