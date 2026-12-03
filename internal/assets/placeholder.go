package assets

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"cherry/data"
	"cherry/internal/itemcode"
)

// Stand-ins for room items the bucket lacks entirely (naot-server). A room or Square whose art is missing asked for every
// file, got 404s and drew nothing (My Room was a green screen without the starter floor and wallpaper) or loaded slowly.
// An item the original index does not list gets:
//   - a floor tile: the files of the original floor tile standInFloor;
//   - a wallpaper (room category WA): the files of the original wallpaper standInWall;
//   - any other interior item: a Cherry-drawn sprite of its category (data/interiorstandins), several per category,
//     the variant picked by id so an item always looks the same. Served from memory, never from the bucket.
// The floor and wallpaper stand-ins are served from their own keys; nothing is copied.

const (
	standInFloor = 121500403 // RUTI000B7, light wood floor
	standInWall  = 121400642 // RUWA000HU, beige wallpaper with a wood skirting board
	wallCategory = 14        // room category WA (itemcode roomLetters)
)

// standInGroups maps a room category's letters to the sprite group; any other category uses "gen".
var standInGroups = map[string]string{"GO": "go", "TD": "td", "CH": "ch", "PL": "pl", "TA": "ta", "TB": "ta", "BE": "be", "EL": "el",
	"FD": "fd", "GC": "gc", "KI": "ki", "CL": "cl", "DR": "cl", "BA": "ba", "PR": "pr"}

// standInInfo are the item infos of the sprites: an object stands on its tile, a flat floor piece (group td) has no tap
// flag. 1x1 tile, only the bl and fl views of layer 0 (dirMask 80). The columns are those of 1409_iteminfo.artsitem of
// original items of the same kind (4x1 shelf, 10x11 flat piece), see thumbs.GardenRequiredFiles.
const (
	standInObjectInfo = "0;0;3;0;1;1;1;0;0;0;0;2;0;0;0;0;0;0;80;30;0;0;30;9;0;0;9;0;0;0;0;0;0;0;0;1;0;0;0;0;0;0;0;0;0;0;0;2;dp_s411_u0d0a0_l0_r2_i0000_a0.png;sp.png;"
	standInFlatInfo   = "0;0;3;0;1;1;0;0;0;0;0;1;0;0;0;0;0;0;80;0;0;0;10;0;0;0;1;0;0;0;0;0;0;0;0;0;0;0;0;0;0;0;0;0;0;0;0;2;dp_s101100_u0d0a0_l0_r1_i0000_a0.png;sp.png;"
)

type standInSprite struct{ fl, bl []byte }

// standIns are the embedded sprites by group, in file name order (so a variant index is stable). bl is fl mirrored.
var standIns = sync.OnceValue(func() map[string][]standInSprite {
	out := map[string][]standInSprite{}
	ents, err := data.InteriorStandIns.ReadDir("interiorstandins")
	if err != nil {
		return out
	}
	for _, e := range ents { // ReadDir is sorted by name
		fl, err := data.InteriorStandIns.ReadFile("interiorstandins/" + e.Name())
		if err != nil {
			continue
		}
		bl, err := mirrorPNG(fl)
		if err != nil {
			continue
		}
		g, _, _ := strings.Cut(e.Name(), "_")
		out[g] = append(out[g], standInSprite{fl, bl})
	}
	return out
})

func mirrorPNG(b []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r := src.Bounds()
	dst := image.NewNRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			dst.Set(r.Max.X-1-(x-r.Min.X), y, src.At(x, y))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// StandInGroup is the sprite group of room item id: its category's, or "gen" for a category without sprites.
func StandInGroup(id int64) string {
	if code, ok := itemcode.Code(id); ok && len(code) >= 4 {
		if g, ok := standInGroups[code[2:4]]; ok {
			return g
		}
	}
	return "gen"
}

// standInFile is the bytes of file name of the stand-in sprite of room item id; ok is false for a file it has none of.
func standInFile(id int64, name string) ([]byte, bool) {
	g := StandInGroup(id)
	list := standIns()[g]
	if len(list) == 0 {
		list = standIns()["gen"]
	}
	if len(list) == 0 {
		return nil, false
	}
	sp := list[id%int64(len(list))]
	switch name {
	case "fl_l0_a00.png":
		return sp.fl, true
	case "bl_l0_a00.png":
		return sp.bl, true
	case "1409_iteminfo.artsitem":
		if g == "td" {
			return []byte(standInFlatInfo), true
		}
		return []byte(standInObjectInfo), true
	}
	return nil, false
}

// servePlaceholder answers an original item file that streaming failed on: a drawn sprite, or a floor / wallpaper
// stand-in served from the bucket. It reports whether it answered.
func (s *Store) servePlaceholder(w http.ResponseWriter, r *http.Request, key string) bool {
	if kind, id, name, ok := parseOriginalItemKey(key); ok && kind == "interior" && id/100000%100 != wallCategory {
		if ix := s.readyItems.Load(); ix != nil && !ix.Has(kind, id) {
			if b, ok := standInFile(id, name); ok {
				http.ServeContent(w, r, path.Base(key), time.Time{}, bytes.NewReader(b))
				return true
			}
		}
		return false
	}
	pk, ok := s.placeholderKey(key)
	return ok && s.serve(w, r, pk)
}

// placeholderKey is the bucket key of the floor or wallpaper stand-in's file for an original item file at key when the
// original index does not list the item at all (a partly present item keeps its own files and 404s). The index must be loaded.
func (s *Store) placeholderKey(key string) (string, bool) {
	kind, id, name, ok := parseOriginalItemKey(key)
	if !ok {
		return "", false
	}
	ix := s.readyItems.Load()
	if ix == nil || ix.Has(kind, id) {
		return "", false
	}
	switch {
	case kind == "tile":
		return standIn(ix, kind, standInFloor, name)
	case kind == "interior" && id/100000%100 == wallCategory:
		return standIn(ix, kind, standInWall, name)
	}
	return "", false
}

// standIn is the key of file name of the original item kind/id, when the index lists that file.
func standIn(ix *ItemIndex, kind string, id int64, name string) (string, bool) {
	if !ix.HasFile(kind, id, name) {
		return "", false
	}
	return "static/item/" + kind + "/" + strconv.FormatInt(id, 10) + "/" + name, true
}
