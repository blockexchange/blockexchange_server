package core

import (
	"github.com/luanti-golang/maprenderer"
	mtypes "github.com/luanti-golang/types"
)

const (
	// maximum width and height of a rendered preview, larger schemas are cropped to their center
	maxPreviewEdge = 2048
	// small map previews are scaled up (nearest neighbor) to at least this size
	minMapPreviewEdge = 256
	// smallest cube length the isometric renderer supports
	minIsoCubeLen = 8
)

// area of the schema to render, relative to the schema origin
type previewArea struct {
	From    *mtypes.Pos
	To      *mtypes.Pos
	Cropped bool
}

// centeredArea returns the area of the crop size (clamped to the schema size) in the center of the schema
func centeredArea(size, crop *mtypes.Pos) *previewArea {
	from := mtypes.NewPos(0, 0, 0)
	to := mtypes.NewPos(0, 0, 0)
	cropped := false
	for i := range 3 {
		c := max(1, min(crop[i], size[i]))
		if c < size[i] {
			cropped = true
		}
		from[i] = (size[i] - c) / 2
		to[i] = from[i] + c - 1
	}
	return &previewArea{From: from, To: to, Cropped: cropped}
}

func isoImageFits(size *mtypes.Pos, cube_len int) bool {
	w, h := maprenderer.GetIsometricImageSize(size, cube_len)
	return w <= maxPreviewEdge && h <= maxPreviewEdge
}

// isoPreviewArea returns the cube length and area of the isometric previews:
// the whole schema if it fits into the maximum image size, its center otherwise
// (full height if possible, the footprint is cropped first)
func isoPreviewArea(size *mtypes.Pos) (int, *previewArea) {
	max_axis := max(size.X(), size.Y(), size.Z())
	for _, cube_len := range []int{48, 16, minIsoCubeLen} {
		if cube_len == 48 && max_axis > 10 || cube_len == 16 && max_axis > 50 {
			// small schemas only, larger cubes on bigger schemas are too detailed
			continue
		}
		if isoImageFits(size, cube_len) {
			return cube_len, centeredArea(size, size)
		}
	}

	// cropping needed, image size at the minimal cube length (8):
	// width = (x + z) * 4, height = (x + z) * 2 + y * 4
	sx, sy, sz := float64(size.X()), float64(size.Y()), float64(size.Z())
	edge := float64(maxPreviewEdge)
	var f_xz, f_y float64
	if sy*4 <= edge/2 {
		// keep the full height, crop the footprint
		footprint := min(edge/4, (edge-sy*4)/2)
		f_xz = footprint / (sx + sz)
		f_y = 1
	} else {
		// too tall: crop all axes evenly
		f_xz = min(edge/((sx+sz)*4), edge/((sx+sz)*2+sy*4))
		f_y = f_xz
	}
	crop := mtypes.NewPos(int(sx*min(f_xz, 1)), int(sy*min(f_y, 1)), int(sz*min(f_xz, 1)))
	return minIsoCubeLen, centeredArea(size, crop)
}

// mapPreviewArea returns the area of the map preview (1 pixel per node): the whole schema, or its center
// if the footprint exceeds the maximum image size
func mapPreviewArea(size *mtypes.Pos) *previewArea {
	return centeredArea(size, mtypes.NewPos(maxPreviewEdge, size.Y(), maxPreviewEdge))
}

// mapPreviewScale returns the integer upscaling factor of a map preview of the given area
func mapPreviewScale(area *previewArea) int {
	edge := max(area.To.X()-area.From.X(), area.To.Z()-area.From.Z()) + 1
	return max(1, minMapPreviewEdge/edge)
}
