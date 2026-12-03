package assets

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestMirrorFillsMissingOriginal(t *testing.T) {
	f := newFakeR2(t)
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/static/cache/dye/dye_1.png" || r.URL.Path == "/cherry/manifest/items.json" {
			_, _ = w.Write([]byte("tube"))
			return
		}
		http.NotFound(w, r)
	}))
	defer mirror.Close()
	old := assetMirror
	assetMirror = mirror.URL
	t.Cleanup(func() { assetMirror = old })
	s := New(f.cfg(), t.TempDir())

	local, err := s.Local("static/cache/dye/dye_1.png")
	if err != nil {
		t.Fatalf("mirrored key: %v", err)
	}
	if b, _ := os.ReadFile(local); string(b) != "tube" || !f.has("static/cache/dye/dye_1.png") {
		t.Fatalf("body %q, in bucket %v", b, f.has("static/cache/dye/dye_1.png"))
	}
	if _, err := s.Local("static/cache/dye/absent.png"); err == nil {
		t.Fatal("a key the mirror lacks must stay missing")
	}
	if _, err := s.Local("cherry/manifest/items.json"); err == nil || f.has("cherry/manifest/items.json") {
		t.Fatal("Cherry-made keys must not be mirrored")
	}
}
