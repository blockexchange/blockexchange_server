package core

import (
	"testing"

	"github.com/luanti-golang/maprenderer"
	mtypes "github.com/luanti-golang/types"
	"github.com/stretchr/testify/assert"
)

func areaSize(a *previewArea) *mtypes.Pos {
	return mtypes.NewPos(a.To.X()-a.From.X()+1, a.To.Y()-a.From.Y()+1, a.To.Z()-a.From.Z()+1)
}

func TestIsoPreviewAreaSmall(t *testing.T) {
	cube_len, area := isoPreviewArea(mtypes.NewPos(5, 3, 8))
	assert.Equal(t, 48, cube_len)
	assert.False(t, area.Cropped)
	assert.Equal(t, mtypes.NewPos(0, 0, 0), area.From)
	assert.Equal(t, mtypes.NewPos(4, 2, 7), area.To)

	cube_len, area = isoPreviewArea(mtypes.NewPos(40, 20, 30))
	assert.Equal(t, 16, cube_len)
	assert.False(t, area.Cropped)

	cube_len, area = isoPreviewArea(mtypes.NewPos(200, 60, 200))
	assert.Equal(t, 8, cube_len)
	assert.False(t, area.Cropped)
	assert.Equal(t, mtypes.NewPos(199, 59, 199), area.To)
}

func TestIsoPreviewAreaShrinksCubes(t *testing.T) {
	// 50 nodes wide would be 50*16 + 50*16 = 1600px, 49 tall: 800 + 49*8 = 1192px: fits at 16
	cube_len, _ := isoPreviewArea(mtypes.NewPos(50, 49, 50))
	assert.Equal(t, 16, cube_len)
	// a tall tower doesn't fit at 16: (10+10)*8 wide, 20*4 + 300*8 = 2480 tall
	cube_len, area := isoPreviewArea(mtypes.NewPos(10, 300, 10))
	assert.Equal(t, 8, cube_len)
	assert.False(t, area.Cropped)
}

func TestIsoPreviewAreaCropped(t *testing.T) {
	for _, size := range []*mtypes.Pos{
		mtypes.NewPos(1000, 150, 1000),
		mtypes.NewPos(3000, 20, 100),
		mtypes.NewPos(64, 2000, 64),
		mtypes.NewPos(5000, 5000, 5000),
	} {
		cube_len, area := isoPreviewArea(size)
		assert.Equal(t, 8, cube_len, size)
		assert.True(t, area.Cropped, size)
		crop := areaSize(area)
		assert.True(t, isoImageFits(crop, cube_len), "%s -> %s", size, crop)
		for i := range 3 {
			assert.GreaterOrEqual(t, area.From[i], 0)
			assert.Less(t, area.To[i], size[i])
			assert.GreaterOrEqual(t, crop[i], 1)
		}
		// centered
		assert.InDelta(t, size.X()/2, (area.From.X()+area.To.X())/2, 1)
		assert.InDelta(t, size.Z()/2, (area.From.Z()+area.To.Z())/2, 1)
	}

	// full height kept for flat maps
	_, area := isoPreviewArea(mtypes.NewPos(1000, 150, 1000))
	assert.Equal(t, 0, area.From.Y())
	assert.Equal(t, 149, area.To.Y())
	w, h := maprenderer.GetIsometricImageSize(areaSize(area), 8)
	assert.Greater(t, w, maxPreviewEdge/2)
	assert.LessOrEqual(t, h, maxPreviewEdge)
}

func TestMapPreviewArea(t *testing.T) {
	area := mapPreviewArea(mtypes.NewPos(10, 5, 20))
	assert.False(t, area.Cropped)
	assert.Equal(t, mtypes.NewPos(9, 4, 19), area.To)
	assert.Equal(t, 12, mapPreviewScale(area))

	area = mapPreviewArea(mtypes.NewPos(5000, 100, 1000))
	assert.True(t, area.Cropped)
	assert.Equal(t, mtypes.NewPos(2048, 100, 1000), areaSize(area))
	assert.Equal(t, 1, mapPreviewScale(area))
}
