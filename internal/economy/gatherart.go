package economy

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"cherry/data"
	"cherry/internal/assets"
)

// Stand-in Garden material icons (naot-server). A store without the client's craft icons (static/garden01/items: a
// partial bucket) left the catch card and the Bag on a spinner. A material whose original is missing gets a Cherry-made
// picture instead: a fish drop is the client's fish silhouette tinted per fish, any other material a gem in its colour.

// fishSilhouetteKeys are the store keys of the side-view fish shadow, in order: the 2016 Android set (fishSilhouette),
// then the same frame in the update lists' animation folder (a bucket built from a device has only that one).
var fishSilhouetteKeys = []string{fishSilhouette, "static/animation/fish/fish_ani_0001.png"}

// readFishSilhouette is the first fish shadow the store has.
func readFishSilhouette() ([]byte, error) {
	var err error
	for _, key := range fishSilhouetteKeys {
		var b []byte
		if b, err = assets.Archive.ReadFile(key); err == nil {
			return b, nil
		}
	}
	return nil, err
}

// gatherIconSize is the stand-in's side in pixels. Calibration point: the original craft icons' size is not known here,
// so this is a square guess the client scales into its cell.
const gatherIconSize = 96

// gatherIconPrefix is the dp-cache prefix of the stand-ins; bump it when the drawing changes.
const gatherIconPrefix = "gi2_"

// gatherTints are the Cherry-made colours of the shipped drops (gathering.json); any other material gets a colour from
// its id.
var gatherTints = map[int64]uint32{
	110000: 0x8FA3B0, // Pond Minnow
	111000: 0x6E8B5A, // Pond Perch
	120000: 0xE89AB8, // Lily Carp
	130000: 0xF2B632, // Golden Carp
	131000: 0x5B6FC4, // Moonlit Koi
	132000: 0xE0603C, // Rainbow Koi
	210000: 0x7CC6E8, // Dew Essence
	220000: 0xF08CB4, // Bloom Essence
	230000: 0xF5D04A, // Star Essence
	310000: 0xF1D36B, // Star Fragment
	321000: 0x9BE07A, // Glow Fragment
	330000: 0xA6E3F5, // Crystal Shard
	331000: 0xC8B6F2, // Moon Crystal
}

func gatherTint(item int64) color.NRGBA {
	if hex, ok := gatherTints[item]; ok {
		return rgbHex(hex)
	}
	h := crc32.ChecksumIEEE([]byte(strconv.FormatInt(item, 10)))
	return rgbHex(0x404040 | h&0xBFBFBF)
}

// gatherIsFish reports whether item is one of the fish drops.
func gatherIsFish(item int64) bool {
	return slices.ContainsFunc(ActiveGathering().Drops["fish"], func(d GatherDrop) bool { return d.Item == item })
}

// gatherStandIn is the stand-in PNG of a known material: the embedded Cherry-made icon, else a drawn one cached in dp-cache.
func gatherStandIn(item int64) ([]byte, bool) {
	if b, err := data.GatherIcons.ReadFile("gathericons/" + strconv.FormatInt(item, 10) + ".png"); err == nil {
		return b, true
	}
	fish := gatherIsFish(item)
	tint := gatherTint(item)
	show := fmt.Sprintf("%d %t %v", gatherIconSize, fish, tint)
	return cherryPNG(gatherIconPrefix, strconv.FormatInt(item, 10), show, func() image.Image {
		img := image.NewNRGBA(image.Rect(0, 0, gatherIconSize, gatherIconSize))
		if fish {
			if fishImg, ok := tintedFish(tint); ok {
				spinPaste(img, gachaFit(fishImg, gatherIconSize*9/10), gatherIconSize/2, gatherIconSize/2)
				return img
			}
		}
		drawGem(img, tint)
		return img
	})
}

// tintedFish is the fish shadow filled with tint, with a white eye near the snout (the head points right).
func tintedFish(tint color.NRGBA) (image.Image, bool) {
	raw, err := readFishSilhouette()
	if err != nil {
		return nil, false
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, false
	}
	b := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			_, _, _, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			c := tint
			c.A = uint8(a >> 8)
			out.SetNRGBA(x, y, c)
		}
	}
	ex, ey := b.Dx()*86/100, b.Dy()*60/100
	for y := ey - 2; y <= ey+2; y++ {
		for x := ex - 2; x <= ex+2; x++ {
			if (x-ex)*(x-ex)+(y-ey)*(y-ey) <= 4 && out.NRGBAAt(x, y).A > 0 {
				out.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
			}
		}
	}
	return out, true
}

// drawGem draws a diamond of tint in the middle of img, its upper half lighter.
func drawGem(img *image.NRGBA, tint color.NRGBA) {
	s := img.Bounds().Dx()
	cx, cy, r := s/2, s/2, s*3/8
	light := color.NRGBA{uint8((int(tint.R) + 255) / 2), uint8((int(tint.G) + 255) / 2), uint8((int(tint.B) + 255) / 2), 255}
	draw.Draw(img, img.Bounds(), image.Transparent, image.Point{}, draw.Src)
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			if abs(x-cx)+abs(y-cy) > r {
				continue
			}
			c := tint
			if y < cy {
				c = light
			}
			img.SetNRGBA(x, y, c)
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// serveGatherStandIn writes the stand-in of item; false when item is not a material.
func serveGatherStandIn(w http.ResponseWriter, item int64) bool {
	if _, ok := GatherMaterialByID(item); !ok {
		return false
	}
	b, ok := gatherStandIn(item)
	if !ok {
		return false
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(b)
	return true
}

// gatherCraftItem is the material id of a craft-folder icon path, "garden01/items/item<id>.png".
func gatherCraftItem(rel string) (int64, bool) {
	name, ok := strings.CutPrefix(rel, "garden01/items/item")
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(strings.TrimSuffix(name, ".png"), 10, 64)
	return id, err == nil && strings.HasSuffix(name, ".png")
}

// ServeGatherStandIn answers GET /garden01/items/item<id>.png with the stand-in when the store had no original (the
// caller tries the store first, streaming or not). Anything else returns false.
func ServeGatherStandIn(w http.ResponseWriter, r *http.Request) bool {
	rel, ok := assets.CraftRel(r.URL.Path)
	if !ok || r.Method != http.MethodGet {
		return false
	}
	id, ok := gatherCraftItem(rel)
	return ok && serveGatherStandIn(w, id)
}
