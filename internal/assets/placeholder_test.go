package assets

import (
	"bytes"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// An interior item the index does not list gets a drawn sprite of its category; a listed item keeps its own 404, other
// kinds and files without a stand-in fall through, and an unknown category gets the generic sprite.
func TestPlaceholderInterior(t *testing.T) {
	f := newFakeR2(t)
	s, _ := webStore(t, f)
	readyItem(s, "interior", 120000001, "1409_iteminfo.artsitem")
	for _, c := range []struct {
		id    int64
		group string
		flat  bool
	}{{122003256, "go", false}, {121704073, "td", true}, {120400100, "ch", false}, {120300005, "ta", false}, {120500000, "cl", false}, {121300006, "gen", false}} {
		if g := StandInGroup(c.id); g != c.group {
			t.Errorf("StandInGroup(%d) = %q, want %q", c.id, g, c.group)
		}
		base := "/arts_item_interior_" + strconv.FormatInt(c.id, 10) + "/"
		fl, _ := get(t, s, base+"fl_l0_a00.png")
		bl, _ := get(t, s, base+"bl_l0_a00.png")
		info, _ := get(t, s, "/img/read"+base+"1409_iteminfo.artsitem")
		if fl.Code != http.StatusOK || bl.Code != http.StatusOK || info.Code != http.StatusOK {
			t.Fatalf("id %d: fl %d bl %d info %d, want 200s", c.id, fl.Code, bl.Code, info.Code)
		}
		a, err1 := png.DecodeConfig(bytes.NewReader(fl.Body.Bytes()))
		b, err2 := png.DecodeConfig(bytes.NewReader(bl.Body.Bytes()))
		if err1 != nil || err2 != nil || a != b || a.Width < 40 {
			t.Errorf("id %d: fl %v bl %v (%v %v), want PNGs of one size", c.id, a, b, err1, err2)
		}
		if bytes.Equal(fl.Body.Bytes(), bl.Body.Bytes()) {
			t.Errorf("id %d: bl is not the mirror of fl", c.id)
		}
		if c.flat != strings.HasPrefix(info.Body.String(), standInFlatInfo[:20]) || !strings.HasPrefix(info.Body.String(), "0;0;3;0;1;1;") {
			t.Errorf("id %d: item info %q", c.id, info.Body.String())
		}
	}
	for _, target := range []string{
		"/arts_item_interior_120000001/bl_l0_a00.png",       // listed item: its own file is missing, no stand-in
		"/arts_item_dress_225999999/1409_iteminfo.artsitem", // not interior
		"/arts_item_interior_122003256/122003256.aniproj",   // a file the stand-in does not have
		"/arts_item_interior_122003256/dp.png",              // thumbnails stay Cherry's own
	} {
		if _, handled := get(t, s, target); handled {
			t.Errorf("%s answered with a stand-in", target)
		}
	}
}

// The variant is id mod the group's count, so an item always looks the same, and every GO / TD id gets one of several.
func TestStandInVariants(t *testing.T) {
	n := len(standIns()["go"])
	if n < 8 || len(standIns()["td"]) < 6 || len(standIns()["gen"]) < 2 {
		t.Fatalf("go %d td %d gen %d sprites, want 8 / 6 / 2", n, len(standIns()["td"]), len(standIns()["gen"]))
	}
	seen := map[string]bool{}
	for id := int64(122000000); id < 122000000+int64(n); id++ {
		a, _ := standInFile(id, "fl_l0_a00.png")
		b, _ := standInFile(id+int64(n), "fl_l0_a00.png")
		if !bytes.Equal(a, b) {
			t.Errorf("id %d and %d differ, want the same variant", id, id+int64(n))
		}
		seen[string(a)] = true
	}
	if len(seen) != n {
		t.Errorf("%d consecutive GO ids use %d sprites, want %d", n, len(seen), n)
	}
}

// A missing floor tile or wallpaper gets the stand-in original's own file; a missing stand-in file falls through.
func TestPlaceholderFloorAndWall(t *testing.T) {
	f := newFakeR2(t)
	f.put("static/item/tile/121500403/tile_1.png", []byte("FLOOR"))
	f.put("static/item/interior/121400642/wall_l_1.png", []byte("WALL-L"))
	s, _ := webStore(t, f)
	ix := newItemIndex()
	ix.add("tile", 121500403, "tile_1.png")
	ix.add("interior", 121400642, "wall_l_1.png")
	s.items = ix
	s.readyItems.Store(ix)
	for target, want := range map[string]string{
		"/arts_item_tile_121500536/tile_1.png":                "FLOOR",
		"/img/read/arts_item_interior_121400639/wall_l_1.png": "WALL-L",
	} {
		rec, handled := get(t, s, target)
		if !handled || rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Errorf("%s: handled=%v code=%d body=%q, want 200 %q", target, handled, rec.Code, rec.Body.String(), want)
		}
	}
	for _, target := range []string{
		"/arts_item_interior_121400639/wall_r_1.png",  // the stand-in has no such file in the index
		"/arts_item_interior_121400639/bl_l0_a00.png", // a wallpaper never gets the box
		"/arts_item_tile_121500403/tile_1.png",        // listed: served as itself by the normal route, not here
	} {
		rec, handled := get(t, s, target)
		if target == "/arts_item_tile_121500403/tile_1.png" {
			if !handled || rec.Body.String() != "FLOOR" {
				t.Errorf("%s: handled=%v body=%q, want its own FLOOR", target, handled, rec.Body.String())
			}
			continue
		}
		if handled {
			t.Errorf("%s answered %q, want not answered", target, rec.Body.String())
		}
	}
}
