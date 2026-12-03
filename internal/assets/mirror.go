package assets

import (
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// naot-server: a partial bucket fills its gaps from a mirror. CHERRY_ASSET_MIRROR is the public base URL of a full
// bucket (e.g. https://cherry-assets.festivity.moe/); a key the bucket does not hold is read from <base><key> and,
// on a 200, written into the bucket, so every later read (and the next listing) finds it. Only originals (static/)
// and converted items (cherry/item/) are mirrored: Cherry-made indexes and overlays stay the server's own.
var assetMirror = strings.TrimSuffix(os.Getenv("CHERRY_ASSET_MIRROR"), "/")

var mirrorHTTP = &http.Client{Timeout: 60 * time.Second}

// maxMirrorBody bounds one mirrored file (the largest originals are map packs of a few MB).
const maxMirrorBody = 64 << 20

// fillFromMirror copies key from the mirror into the bucket and reports whether it did.
func (s *Store) fillFromMirror(ctx context.Context, key string) bool {
	if assetMirror == "" || (!strings.HasPrefix(key, "static/") && !strings.HasPrefix(key, CherryPrefix+"item/")) {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetMirror+"/"+escapeKey(key), nil)
	if err != nil {
		return false
	}
	resp, err := mirrorHTTP.Do(req)
	if err != nil {
		log.Printf("cherry: mirror %s: %v", key, err)
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxMirrorBody+1))
	if err != nil || len(body) > maxMirrorBody || (resp.ContentLength >= 0 && int64(len(body)) != resp.ContentLength) {
		log.Printf("cherry: mirror %s: incomplete body", key)
		return false
	}
	if err := s.client.Put(ctx, key, body, resp.Header.Get("Content-Type")); err != nil {
		log.Printf("cherry: mirror %s: put: %v", key, err)
		return false
	}
	log.Printf("cherry: mirrored %s (%d bytes)", key, len(body))
	return true
}
