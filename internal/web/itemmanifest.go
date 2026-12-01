package web

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"cherry/internal/assets"
)

// Item resource manifest (naot-server). Raspberry's "download all item resources" button (Settings → Manage Storage)
// fetches GET /cherry/items/manifest.txt: one line per original item file the store holds, "<kind>/<id>/<file>", the
// same path the client keeps under its cache item/ folder and downloads from /arts_item_<kind>_<id>/<file> on demand.
// The client fetches every listed file it does not have yet, so shops and rooms stop waiting on art.

var itemManifest struct {
	sync.Mutex
	ix   *assets.ItemIndex
	body []byte // gzip
	n    int
}

// itemManifestBody is the gzipped manifest of the current item index, built once per index.
func itemManifestBody() ([]byte, int) {
	ix := assets.Archive.Items()
	itemManifest.Lock()
	defer itemManifest.Unlock()
	if itemManifest.body != nil && itemManifest.ix == ix {
		return itemManifest.body, itemManifest.n
	}
	var plain strings.Builder
	n := 0
	for _, kind := range ix.Kinds() {
		for _, id := range ix.IDs(kind) {
			prefix := kind + "/" + strconv.FormatInt(id, 10) + "/"
			for _, name := range ix.Names(kind, id) {
				// A "<name>__" file is a device's unfinished download copied in with a backup (empty, 33 of them in
				// naot-server's bucket): never a file the game asks for.
				if strings.HasSuffix(name, "__") {
					continue
				}
				plain.WriteString(prefix)
				plain.WriteString(name)
				plain.WriteByte('\n')
				n++
			}
		}
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	_, _ = zw.Write([]byte(plain.String()))
	_ = zw.Close()
	itemManifest.ix, itemManifest.body, itemManifest.n = ix, buf.Bytes(), n
	return itemManifest.body, n
}

// handleItemManifest serves GET /cherry/items/manifest.txt (gzip; X-Cherry-Files is the line count).
func handleItemManifest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	body, n := itemManifestBody()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("X-Cherry-Files", strconv.Itoa(n))
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}
