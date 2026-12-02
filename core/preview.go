package core

import (
	"blockexchange/parser"
	"blockexchange/types"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"sync"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/luanti-golang/colormapping"
	"github.com/luanti-golang/maprenderer"
	mtypes "github.com/luanti-golang/types"
	"github.com/nfnt/resize"
	"github.com/sirupsen/logrus"
)

var cm *colormapping.ColorMapping = colormapping.NewColorMapping()
var airOnlyMapblock = &parser.ParsedSchemaPart{}

func init() {
	err := cm.LoadDefaults()
	if err != nil {
		panic(err)
	}
}

// getNodeAccessor returns a cached node accessor of the schema, shared by all preview renders of a schema
func (c *Core) getNodeAccessor(schema *types.Schema) mtypes.NodeAccessor {
	cache := expirable.NewLRU[int64, *parser.ParsedSchemaPart](1000, nil, time.Second*60)

	return func(p *mtypes.Pos) (*mtypes.Node, error) {
		po := p.Divide(16).Multiply(16)

		key := int64(po[0]) +
			int64(po[1])<<16 +
			int64(po[2])<<32

		mapblock, found := cache.Get(key)
		if found && mapblock == airOnlyMapblock {
			return nil, nil
		}

		if !found {
			schemapart, err := c.repos.SchemaPartRepo.GetBySchemaUIDAndOffset(schema.UID, po[0], po[1], po[2])
			if err != nil {
				return nil, fmt.Errorf("get schemapart error @ %s: %v", p, err)
			}

			if schemapart != nil {
				mapblock, err = parser.ParseSchemaPart(schemapart)
				if err != nil {
					return nil, fmt.Errorf("parse error @ %s: %v", p, err)
				}

				if mapblock.IsAirOnly() {
					// mark as air-only
					cache.Add(key, airOnlyMapblock)
					return nil, nil
				}

				cache.Add(key, mapblock)
			} else {
				// not found, mark as air-only
				cache.Add(key, airOnlyMapblock)
				return nil, nil
			}
		}

		rel_pos := p.Subtract(po)
		index := mapblock.GetIndex(rel_pos.X(), rel_pos.Y(), rel_pos.Z())
		if index >= len(mapblock.NodeIDS) {
			return nil, fmt.Errorf("index mismatch: got %d, length: %d, rel_pos: %s, abs_pos: %s", index, len(mapblock.NodeIDS), rel_pos, p)
		}
		nodeid := mapblock.NodeIDS[index]

		return &mtypes.Node{
			Name:   mapblock.NodeNameLookup[nodeid],
			Param1: int(mapblock.Param1[index]),
			Param2: int(mapblock.Param2[index]),
			Pos:    p,
		}, nil
	}
}

// serializes the preview renders of this process (memory and cpu heavy)
var previewLock sync.Mutex

// isometric camera directions of the rotations (see maprenderer.IsoRenderOpts)
var isoRotations = []struct {
	kind      types.SchemaScreenshotKind
	rotation  int
	direction string
}{
	{types.SchemaScreenshotKindIso0, 0, "south-west"},
	{types.SchemaScreenshotKindIso90, 90, "south-east"},
	{types.SchemaScreenshotKindIso180, 180, "north-east"},
	{types.SchemaScreenshotKindIso270, 270, "north-west"},
}

type previewRender struct {
	kind   types.SchemaScreenshotKind
	title  string
	render func() (image.Image, error)
}

func previewTitle(title string, area *previewArea) string {
	if area.Cropped {
		return title + " (center)"
	}
	return title
}

func previewRenders(na mtypes.NodeAccessor, size *mtypes.Pos) []*previewRender {
	renders := []*previewRender{}

	cube_len, iso_area := isoPreviewArea(size)
	for _, r := range isoRotations {
		opts := maprenderer.NewDefaultIsoRenderOpts()
		opts.EnableTransparency = true
		opts.CubeLen = cube_len
		opts.Rotation = r.rotation
		renders = append(renders, &previewRender{
			kind:  r.kind,
			title: previewTitle("Isometric view from the "+r.direction, iso_area),
			render: func() (image.Image, error) {
				return maprenderer.RenderIsometric(na, cm.GetColor, iso_area.From, iso_area.To, opts)
			},
		})
	}

	map_area := mapPreviewArea(size)
	renders = append(renders, &previewRender{
		kind:  types.SchemaScreenshotKindMap,
		title: previewTitle("Map overview", map_area),
		render: func() (image.Image, error) {
			height := map_area.To.Y() - map_area.From.Y() + 1
			img, err := maprenderer.RenderMap(na, cm.GetColor, map_area.From, map_area.To, &maprenderer.MapRenderOpts{
				HeightShading:   true,
				ContourInterval: max(4, height/8),
				ElevationTint:   20,
			})
			if err != nil {
				return nil, err
			}
			scale := mapPreviewScale(map_area)
			if scale == 1 {
				return img, nil
			}
			b := img.Bounds()
			return resize.Resize(uint(b.Dx()*scale), uint(b.Dy()*scale), img, resize.NearestNeighbor), nil
		},
	})

	return renders
}

// UpdatePreviews renders and stores all preview kinds of the schema (types.SchemaScreenshotKinds).
// A failed kind keeps its previous image, the errors of all kinds are returned joined.
func (c *Core) UpdatePreviews(schema *types.Schema) error {
	previewLock.Lock()
	defer previewLock.Unlock()

	// the mtime before rendering: changes during the render are picked up by the next update job run
	mtimes, err := c.repos.SchemaRepo.GetSchemaMtimes([]string{schema.UID})
	if err != nil {
		return fmt.Errorf("get mtime: %w", err)
	}
	mtime, found := mtimes[schema.UID]
	if !found {
		return fmt.Errorf("schema not found: %s", schema.UID)
	}

	errs := []error{}
	size := mtypes.NewPos(schema.SizeX, schema.SizeY, schema.SizeZ)
	if size.X() <= 0 || size.Y() <= 0 || size.Z() <= 0 {
		errs = append(errs, fmt.Errorf("invalid schema size: %s", size))
	} else {
		na := c.getNodeAccessor(schema)
		for _, r := range previewRenders(na, size) {
			err = c.savePreview(schema, r)
			if err != nil {
				errs = append(errs, fmt.Errorf("preview %s: %w", r.kind, err))
			}
		}
	}

	// set on errors too: a broken schema isn't re-rendered on every job run (the manual update still works)
	err = c.repos.SchemaRepo.SetPreviewMtime(schema.UID, mtime)
	if err != nil {
		errs = append(errs, fmt.Errorf("set preview mtime: %w", err))
	}

	err = errors.Join(errs...)
	if err != nil {
		return fmt.Errorf("schema %s: %w", schema.UID, err)
	}
	return nil
}

func (c *Core) savePreview(schema *types.Schema, r *previewRender) error {
	img, err := r.render()
	if err != nil {
		return fmt.Errorf("render: %w", err)
	}

	buf := bytes.NewBuffer([]byte{})
	err = png.Encode(buf, img)
	if err != nil {
		return fmt.Errorf("encode: %w", err)
	}

	return c.repos.SchemaScreenshotRepo.Save(&types.SchemaScreenshot{
		SchemaUID: schema.UID,
		Kind:      r.kind,
		Created:   time.Now().UnixMilli(),
		Type:      "image/png",
		Title:     r.title,
		Data:      buf.Bytes(),
	})
}

// UpdateOutdatedPreviews re-renders the previews of the schemas changed after their last render,
// skips the schemas changed in the last minutes (still being edited)
func (c *Core) UpdateOutdatedPreviews(batch_size int, debounce time.Duration) error {
	list, err := c.repos.SchemaRepo.GetSchemasWithOutdatedPreview(time.Now().Add(-debounce).UnixMilli(), batch_size)
	if err != nil {
		return fmt.Errorf("outdated previews: %w", err)
	}

	for _, schema := range list {
		logrus.WithFields(logrus.Fields{
			"uid":   schema.UID,
			"mtime": schema.Mtime,
		}).Debug("Updating schema previews")

		err = c.UpdatePreviews(schema)
		if err != nil {
			// logged per schema, the job continues
			logrus.WithError(err).WithField("uid", schema.UID).Error("schema preview update")
		}
	}
	return nil
}
