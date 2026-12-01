package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cherry/internal/testutil"
)

// TestItemManifest: the manifest lists every original item file as kind/id/file, gzipped, with the count header.
func TestItemManifest(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"dress/225000001/dp.png", "dress/225000001/fl_l0_a00.png", "interior/121700001/1409_iteminfo.artsitem", "dress/225000001/0_0.png__"} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	testutil.SetArchive(t, map[string][]string{"static/item/": {root}})
	rec := httptest.NewRecorder()
	handleItemManifest(rec, httptest.NewRequest(http.MethodGet, "/cherry/items/manifest.txt", nil))
	if rec.Code != 200 || rec.Header().Get("Content-Encoding") != "gzip" || rec.Header().Get("X-Cherry-Files") != "3" {
		t.Fatalf("manifest = %d %v", rec.Code, rec.Header())
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(zr)
	want := "dress/225000001/dp.png\ndress/225000001/fl_l0_a00.png\ninterior/121700001/1409_iteminfo.artsitem\n"
	if string(b) != want {
		t.Fatalf("manifest body = %q, want %q", b, want)
	}
	if !strings.HasSuffix(string(b), "\n") {
		t.Fatal("no trailing newline")
	}
}
