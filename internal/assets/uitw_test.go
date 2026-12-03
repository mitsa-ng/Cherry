package assets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func uiStore(t *testing.T, orig []byte) *Store {
	t.Helper()
	mans := make([]*Manifest, len(Categories))
	for i, cat := range Categories {
		mans[i] = &Manifest{Cat: cat}
		if cat == "ui" {
			mans[i].Entries = []Entry{{Path: "UIImage_hd/a.png", Size: int64(len(orig)), MD5: upperMD5(orig)}, {Path: "UIImage_hd/b.png", Size: 1, MD5: upperMD5([]byte("b"))}}
			mans[i].Version = Version(mans[i].Entries)
		}
	}
	s := &Store{streaming: true}
	s.loadMu.Lock()
	s.state.Store(s.buildState(mans, &PackManifest{}))
	s.loadMu.Unlock()
	return s
}

func TestUITwOverlay(t *testing.T) {
	s := uiStore(t, []byte("english art"))
	check0 := s.state.Load().check
	en0 := overlayGet(s, "/arts_ui_ini_30868/update_en.ini").Body.String()
	tw0 := overlayGet(s, "/arts_ui_ini_30868/update_tw.ini").Body.String()
	tw := []byte("zh-TW art")
	if err := s.SetUITwOverlay(map[string][]byte{"UIImage_hd/a.png": tw, "UIImage_hd/nolisted.png": tw}); err != nil {
		t.Fatal(err)
	}
	twIni := overlayGet(s, "/arts_ui_ini_30868/update_tw.ini").Body.String()
	if !strings.Contains(twIni, "size=9,/UIImage_hd/a.png:version="+upperMD5(tw)) || strings.Contains(twIni, "nolisted") || !strings.Contains(twIni, "/UIImage_hd/b.png") {
		t.Fatalf("tw list:\n%s", twIni)
	}
	if got := overlayGet(s, "/arts_ui_ini_30868/update_en.ini").Body.String(); got != en0 {
		t.Fatalf("en list changed:\n%s", got)
	}
	if s.state.Load().check == check0 {
		t.Fatal("the ui version must change with the overlay")
	}
	if rec := overlayGet(s, "/arts_ui_tw_30868/UIImage_hd/a.png"); rec.Code != 200 || rec.Body.String() != string(tw) {
		t.Fatalf("tw file = %d %q", rec.Code, rec.Body.String())
	}
	if rec := overlayGet(s, "/arts_ui_en_30868/UIImage_hd/a.png"); rec.Body.String() == string(tw) {
		t.Fatal("the en route served the tw overlay")
	}
	if rec := overlayGet(s, "/arts_ui_tw_30868/UIImage_hd/b.png"); rec.Body.String() == string(tw) {
		t.Fatal("a file without an overlay was replaced")
	}
	if err := s.SetUITwOverlay(nil); err != nil {
		t.Fatal(err)
	}
	if got := overlayGet(s, "/arts_ui_ini_30868/update_tw.ini").Body.String(); got != tw0 || s.state.Load().check != check0 {
		t.Fatalf("cleared: tw list\n%s", got)
	}
	if rec := overlayGet(s, "/arts_ui_tw_30868/UIImage_hd/a.png"); rec.Body.String() == string(tw) {
		t.Fatal("cleared overlay still served")
	}
}

func TestLoadUITw(t *testing.T) {
	dir := t.TempDir()
	good, bad := []byte("new art"), []byte("tampered")
	writeKey(t, dir, "ui-tw/"+"UIImage_hd/a.png", good)
	writeKey(t, dir, "ui-tw/"+"UIImage_hd/b.png", bad)
	// image agent's format: <path> <new md5> <original md5>
	writeKey(t, dir, "ui-tw/manifest.txt", []byte("UIImage_hd/a.png "+upperMD5(good)+" 0\nUIImage_hd/b.png "+upperMD5([]byte("x"))+" 0\n"))
	s := uiStore(t, []byte("english art"))
	s.mounts = map[string][]string{"cherry/": {dir}}
	if err := s.LoadUITw(); err != nil {
		t.Fatal(err)
	}
	if rec := overlayGet(s, "/arts_ui_tw_1/UIImage_hd/a.png"); rec.Body.String() != string(good) {
		t.Fatalf("a.png = %d %q", rec.Code, rec.Body.String())
	}
	if rec := overlayGet(s, "/arts_ui_tw_1/UIImage_hd/b.png"); rec.Body.String() == string(bad) {
		t.Fatal("a file with a wrong md5 was served")
	}
	s.mounts = map[string][]string{"cherry/": {t.TempDir()}} // no manifest: old behaviour
	if err := s.LoadUITw(); err != nil {
		t.Fatal(err)
	}
	if rec := overlayGet(s, "/arts_ui_tw_1/UIImage_hd/a.png"); rec.Body.String() == string(good) {
		t.Fatal("overlay survived a missing manifest")
	}
}

func writeKey(t *testing.T, dir, rel string, b []byte) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
