package thumbs

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"net/http"
	"strconv"
	"strings"

	"cherry/internal/assets"
	"cherry/internal/httpx"
)

// Flooring preview (naot-server). The Interior Shop's big preview pane draws a flooring from the item folder's ex.png
// (NaDpSprite::AddDPSpriteForTile 0x20cfb54 creates dp.png, then ex.png). No backup holds an ex.png for any tile item, so
// the pane spun forever (Omatsuri #issues "Unable to view the flooring preview"). Cherry draws one: the tile's diamond
// (the first 2h x h cell of tile_1.png, a row of identical diamonds) laid out as a tilePreviewSide x tilePreviewSide floor.

// tilePreviewSide is the preview floor's size in tiles. Calibration point: the original ex.png size is not known.
const tilePreviewSide = 4

// ParseTileExPath reports the tile item id of an ex.png request (/arts_item_tile_<id>/ex.png, also under /img/read).
func ParseTileExPath(path string) (int64, bool) {
	rest, ok := strings.CutPrefix(path, "/img/read")
	if !ok {
		rest = path
	}
	rest, ok = strings.CutPrefix(rest, "/arts_item_tile_")
	if !ok {
		return 0, false
	}
	id, ok := strings.CutSuffix(rest, "/ex.png")
	if !ok || !httpx.IsAllDigits(id) {
		return 0, false
	}
	n, err := strconv.ParseInt(id, 10, 64)
	return n, err == nil
}

// ServeTileEx answers a tile's ex.png: the archive's own file when it has one, else the drawn floor. A tile without
// tile_1.png is 404.
func ServeTileEx(w http.ResponseWriter, id int64) {
	if b, err := assets.Archive.ReadItem("tile", id, "ex.png"); err == nil {
		dpWritePNG(w, b)
		return
	}
	raw, err := assets.Archive.ReadItem("tile", id, "tile_1.png")
	if err != nil {
		httpx.ServeNotFound(w)
		return
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		httpx.ServeNotFound(w)
		return
	}
	img, ok := tileFloor(src, tilePreviewSide)
	if !ok {
		httpx.ServeNotFound(w)
		return
	}
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		httpx.ServeNotFound(w)
		return
	}
	dpWritePNG(w, buf.Bytes())
}

// tileFloor lays the first diamond of strip (2h wide, h high) out as an n x n isometric floor.
func tileFloor(strip image.Image, n int) (image.Image, bool) {
	b := strip.Bounds()
	h := b.Dy()
	cw := 2 * h
	if h < 2 || b.Dx() < cw || n < 1 {
		return nil, false
	}
	cell := image.Rect(b.Min.X, b.Min.Y, b.Min.X+cw, b.Max.Y)
	out := image.NewNRGBA(image.Rect(0, 0, n*cw, n*h))
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			x := (i-j)*cw/2 + (n-1)*cw/2
			y := (i + j) * h / 2
			draw.Draw(out, image.Rect(x, y, x+cw, y+h), strip, cell.Min, draw.Over)
		}
	}
	return out, true
}
