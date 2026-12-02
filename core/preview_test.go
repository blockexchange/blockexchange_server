package core_test

import (
	"blockexchange/testutils"
	"blockexchange/types"
	"bytes"
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestUpdatePreviews(t *testing.T) {
	c, repos := getTestCore(t)

	u := testutils.CreateUser(repos.UserRepo, t, nil)
	data, err := os.ReadFile("testdata/plain_chest.we")
	assert.NoError(t, err)

	s, err := c.ImportWE(data, u.Name, "preview_test")
	assert.NoError(t, err)
	// completes the import, renders the previews
	s, err = c.PostImport(s)
	assert.NoError(t, err)

	list, err := repos.SchemaScreenshotRepo.GetAllBySchemaUID(s.UID)
	assert.NoError(t, err)
	assert.Equal(t, len(types.SchemaScreenshotKinds), len(list))
	uids := map[types.SchemaScreenshotKind]string{}
	for i, screenshot := range list {
		// display order, metadata only
		assert.Equal(t, types.SchemaScreenshotKinds[i], screenshot.Kind)
		assert.Nil(t, screenshot.Data)
		assert.NotEmpty(t, screenshot.Title)
		uids[screenshot.Kind] = screenshot.UID

		full, err := repos.SchemaScreenshotRepo.GetByUID(screenshot.UID)
		assert.NoError(t, err)
		img, err := png.Decode(bytes.NewReader(full.Data))
		assert.NoError(t, err)
		assert.Greater(t, img.Bounds().Dx(), 0)
	}

	// small map previews are scaled up
	m, err := repos.SchemaScreenshotRepo.GetBySchemaUIDAndKind(s.UID, types.SchemaScreenshotKindMap)
	assert.NoError(t, err)
	if !assert.NotNil(t, m) {
		return
	}
	img, err := png.Decode(bytes.NewReader(m.Data))
	assert.NoError(t, err)
	assert.GreaterOrEqual(t, max(img.Bounds().Dx(), img.Bounds().Dy()), 256)

	// rendered: not outdated
	outdated, err := repos.SchemaRepo.GetSchemasWithOutdatedPreview(time.Now().Add(time.Hour).UnixMilli(), 1000)
	assert.NoError(t, err)
	for _, o := range outdated {
		assert.NotEqual(t, s.UID, o.UID)
	}

	// a re-render replaces the screenshots with new uids, no history
	assert.NoError(t, c.UpdatePreviews(s))
	list, err = repos.SchemaScreenshotRepo.GetAllBySchemaUID(s.UID)
	assert.NoError(t, err)
	assert.Equal(t, len(types.SchemaScreenshotKinds), len(list))
	for _, screenshot := range list {
		assert.NotEqual(t, uids[screenshot.Kind], screenshot.UID)
	}
}

func TestUpdateOutdatedPreviews(t *testing.T) {
	c, repos := getTestCore(t)

	u := testutils.CreateUser(repos.UserRepo, t, nil)
	data, err := os.ReadFile("testdata/plain_chest.we")
	assert.NoError(t, err)
	s, err := c.ImportWE(data, u.Name, "outdated_preview_test")
	assert.NoError(t, err)
	s, err = c.PostImport(s)
	assert.NoError(t, err)

	// simulate an upgrade: no previews, preview_mtime before the mtime
	assert.NoError(t, repos.SchemaRepo.SetPreviewMtime(s.UID, -1))

	// debounced: changed too recently
	outdated, err := repos.SchemaRepo.GetSchemasWithOutdatedPreview(s.Mtime-1, 1000)
	assert.NoError(t, err)
	for _, o := range outdated {
		assert.NotEqual(t, s.UID, o.UID)
	}

	outdated, err = repos.SchemaRepo.GetSchemasWithOutdatedPreview(time.Now().Add(time.Hour).UnixMilli(), 100000)
	assert.NoError(t, err)
	found := false
	for _, o := range outdated {
		found = found || o.UID == s.UID
	}
	assert.True(t, found)

	// renders all outdated schemas (the shared test db may contain others, other packages run concurrently)
	assert.NoError(t, c.UpdateOutdatedPreviews(100000, -time.Hour))
	outdated, err = repos.SchemaRepo.GetSchemasWithOutdatedPreview(time.Now().Add(time.Hour).UnixMilli(), 100000)
	assert.NoError(t, err)
	for _, o := range outdated {
		assert.NotEqual(t, s.UID, o.UID)
	}
	list, err := repos.SchemaScreenshotRepo.GetAllBySchemaUID(s.UID)
	assert.NoError(t, err)
	assert.Equal(t, len(types.SchemaScreenshotKinds), len(list))
}
