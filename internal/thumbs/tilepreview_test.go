package thumbs

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"cherry/internal/testutil"
)

// TestServeTileEx: a flooring whose folder has no ex.png gets a 4 x 4 floor drawn from the first diamond of tile_1.png
// (the shop preview spun forever without it); the paths parse only for tile items, and a tile without tile_1.png is 404.
func TestServeTileEx(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "tile", "121500181")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	strip := image.NewNRGBA(image.Rect(0, 0, 16, 4)) // two 8x4 cells; only the first is used
	for x := 0; x < 8; x++ {
		for y := 0; y < 4; y++ {
			strip.Set(x, y, color.NRGBA{200, 10, 10, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, strip); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tile_1.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.SetArchive(t, map[string][]string{"static/item/": {root}})

	for path, want := range map[string]bool{
		"/arts_item_tile_121500181/ex.png":          true,
		"/img/read/arts_item_tile_121500181/ex.png": true,
		"/arts_item_interior_121500181/ex.png":      false,
		"/arts_item_tile_121500181/dp.png":          false,
		"/arts_item_tile_12x/ex.png":                false,
	} {
		if _, ok := ParseTileExPath(path); ok != want {
			t.Fatalf("ParseTileExPath(%s) = %v, want %v", path, ok, want)
		}
	}
	rec := httptest.NewRecorder()
	ServeTileEx(rec, 121500181)
	if rec.Code != http.StatusOK {
		t.Fatalf("ex.png = %d", rec.Code)
	}
	img, err := png.Decode(rec.Body)
	if err != nil || img.Bounds().Dx() != 32 || img.Bounds().Dy() != 16 {
		t.Fatalf("ex.png = %v, %v; want a 32x16 floor", err, img)
	}
	if _, _, _, a := img.At(16, 8).RGBA(); a == 0 {
		t.Fatal("the floor's centre is empty")
	}
	rec = httptest.NewRecorder()
	ServeTileEx(rec, 121500999)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("a tile without art = %d, want 404", rec.Code)
	}
}
