package economy

import (
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"cherry/internal/testutil"
	"cherry/internal/thumbs"
)

// A store that has the fish shadow only in the update lists' animation folder and no craft icons (a bucket built from a
// device): a fish drop's catch picture is the shadow in its tint, another material a gem, the Bag's craft path answers
// the same picture, and an unknown id stays 404. The Square fish picture finds the shadow there too.
func TestGatherStandInIcons(t *testing.T) {
	dir := t.TempDir()
	shadow := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	for y := 2; y < 8; y++ {
		for x := 2; x < 18; x++ {
			shadow.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 255})
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "fish"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "fish", "fish_ani_0001.png"))
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(f, shadow)
	f.Close()
	testutil.SetArchive(t, map[string][]string{"static/animation/": {dir}})
	old := thumbs.DpCacheDir
	thumbs.DpCacheDir = t.TempDir()
	t.Cleanup(func() { thumbs.DpCacheDir = old })

	get := func(path string, h http.HandlerFunc) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}
	centre := func(rec *httptest.ResponseRecorder) color.NRGBA {
		img, err := png.Decode(rec.Body)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		b := img.Bounds()
		return color.NRGBAModel.Convert(img.At(b.Dx()/2, b.Dy()/2)).(color.NRGBA)
	}

	rec := get("/cherry/garden/items/item130000.png", HandleGatherImage)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("Golden Carp icon = %d", rec.Code)
	}
	if c := centre(rec); c != rgbHex(0xF2B632) {
		t.Errorf("Golden Carp centre = %v, want its tint", c)
	}
	rec = get("/cherry/garden/items/item310000.png", HandleGatherImage)
	if rec.Code != 200 {
		t.Fatalf("Star Fragment icon = %d", rec.Code)
	}
	if c := centre(rec); c.A != 255 {
		t.Errorf("Star Fragment centre = %v, want the gem", c)
	}
	if rec := get("/cherry/garden/items/item999999.png", HandleGatherImage); rec.Code != 404 {
		t.Errorf("unknown material = %d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	if !ServeGatherStandIn(rec, httptest.NewRequest(http.MethodGet, "/garden01/items/item110000.png", nil)) || rec.Code != 200 {
		t.Errorf("craft path stand-in = %d", rec.Code)
	}
	if ServeGatherStandIn(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/garden01/items/item999999.png", nil)) {
		t.Error("craft path served an unknown material")
	}

	for _, fd := range ActiveFishing().Fish {
		if fd.Image == "" {
			if rec := get(FishImageURL(fd.ID)[len("https://play-static.line-scdn.net"):], HandleFishImage); rec.Code != 200 {
				t.Errorf("Square fish %d picture = %d, want the shadow from the animation folder", fd.ID, rec.Code)
			}
			break
		}
	}
}
