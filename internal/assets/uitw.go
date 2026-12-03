package assets

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// The zh-TW UI overlay: Cherry-made replacements of ui files (UIImage_hd/<name>.png with the English baked out) that only
// the Traditional Chinese client gets. The client asks update_tw.ini and /arts_ui_tw_<v>/<rel>, so the language is in the
// URL: the tw ui list names each overlaid file with its own size and MD5 and Cherry serves the bytes from memory on
// /arts_ui_tw_<v>/<rel>. Every other language keeps the original list and R2's file. The ui version covers the overlay.
// Store: cherry/ui-tw/<rel> (bytes) and cherry/ui-tw/manifest.txt, read at startup by LoadUITw.

// UITwPrefix holds the overlay in the bucket; UITwManifestKey lists it.
const (
	UITwPrefix      = CherryPrefix + "ui-tw/"
	UITwManifestKey = UITwPrefix + "manifest.txt"
)

type uiTwSet struct {
	files   map[string][]byte
	entries []Entry
}

// SetUITwOverlay replaces the overlay: ui path (UIImage_hd/x.png) -> bytes (nil or empty clears it). A path the ui list
// does not name is left out of the list (logged). The lists and checkresource2 are rebuilt at once.
func (s *Store) SetUITwOverlay(files map[string][]byte) error {
	if s == nil {
		return nil
	}
	var set *uiTwSet
	if len(files) > 0 {
		set = &uiTwSet{files: files}
		for rel, b := range files {
			if !safeRel(rel) || len(b) == 0 {
				return fmt.Errorf("ui tw overlay: bad file %q", rel)
			}
			set.entries = append(set.entries, Entry{Path: rel, Size: int64(len(b)), MD5: upperMD5(b)})
		}
		slices.SortFunc(set.entries, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	}
	s.loadMu.Lock()
	defer s.loadMu.Unlock()
	s.uiTw = set
	if cur := s.state.Load(); cur != nil {
		s.state.Store(s.buildState(cur.mans, cur.pm))
	}
	return nil
}

func upperMD5(b []byte) string {
	sum := md5.Sum(b)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// uiTwList renders the tw ui list and the ui version over both lists. A path the original list does not name is left out.
func uiTwList(m *Manifest, set *uiTwSet) (string, int) {
	if set == nil {
		return "", m.Version
	}
	out, all := slices.Clone(m.Entries), slices.Clone(m.Entries)
	for _, e := range set.entries {
		i := slices.IndexFunc(out, func(a Entry) bool { return a.Path == e.Path })
		if i < 0 {
			log.Printf("cherry: ui tw overlay: %s replaces no listed file; left out", e.Path)
			continue
		}
		out[i] = e
		all = append(all, Entry{Path: "tw/" + e.Path, Size: e.Size, MD5: e.MD5})
	}
	return (&Manifest{Cat: "ui", Entries: out}).IniBody(nil), Version(all)
}

// serveUITw answers /arts_ui_tw_<v>/<rel> from the overlay. It reports whether it wrote the response.
func (s *Store) serveUITw(w http.ResponseWriter, p string) bool {
	st := s.state.Load()
	if st == nil || st.uiTw == nil {
		return false
	}
	rest, ok := strings.CutPrefix(p, "/arts_ui_tw_")
	if !ok {
		return false
	}
	ver, rel, ok := strings.Cut(rest, "/")
	if !ok || !isDigits(ver) {
		return false
	}
	b, ok := st.uiTw.files[rel]
	if !ok {
		return false
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return true
}

// LoadUITw reads cherry/ui-tw/manifest.txt and its files and installs them as the overlay. Each manifest line is
// "<ui path> <md5> [more fields, ignored]"; a file whose bytes do not match the md5 is skipped (logged). No manifest means no
// overlay. Without streaming there are no lists to carry it.
func (s *Store) LoadUITw() error {
	if !s.Streaming() {
		return nil
	}
	mf, err := s.ReadFile(UITwManifestKey)
	if errors.Is(err, fs.ErrNotExist) {
		return s.SetUITwOverlay(nil)
	}
	if err != nil {
		return err
	}
	files := map[string][]byte{}
	for _, line := range strings.Split(string(mf), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || strings.HasPrefix(f[0], "#") {
			continue
		}
		b, err := s.ReadFile(UITwPrefix + f[0])
		if err != nil {
			return fmt.Errorf("ui tw overlay %s: %w", f[0], err)
		}
		if !strings.EqualFold(upperMD5(b), f[1]) {
			log.Printf("cherry: ui tw overlay: %s does not match its manifest md5; left out", f[0])
			continue
		}
		files[f[0]] = b
	}
	log.Printf("cherry: ui tw overlay: %d files", len(files))
	return s.SetUITwOverlay(files)
}
