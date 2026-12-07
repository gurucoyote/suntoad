package browser

// OCR costs seconds per page, and the same page read twice should cost nothing.
// The key is the document's own bytes plus the page number and the resolution,
// so a changed file is a different key: a stale text cannot turn up under a
// document it does not belong to.
//
// The cache is written every time unless it was switched off on the command
// line - a person who reads the same scan again should not pay again
// (Martin, 2026-11-25).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gurucoyote/suntoad/internal/ocr/blocks"
	"github.com/gurucoyote/suntoad/profile"
)

// NoOCRCache switches the page cache off. cmd/st sets it from --ocr-cache=false;
// nothing else should have to.
var NoOCRCache bool

// ocrCache keeps the recognised blocks of single pages as JSON.
type ocrCache struct {
	dir string // empty when there is no place to keep them
}

// newOCRCache finds the folder. A profile that cannot be read is not an error:
// the cache is an offer, not a requirement.
func newOCRCache() *ocrCache {
	if NoOCRCache {
		return &ocrCache{}
	}
	dir, err := profile.Dir("ocr-cache")
	if err != nil {
		return &ocrCache{}
	}
	return &ocrCache{dir: dir}
}

// key names one page: the document, the page, the resolution.
func (c *ocrCache) key(raw []byte, page int, dpi int) string {
	sum := sha256.Sum256(raw)
	return fmt.Sprintf("%s-p%04d-%ddpi", hex.EncodeToString(sum[:8]), page, dpi)
}

// load gives back the blocks of a page that was read before.
func (c *ocrCache) load(raw []byte, page int, dpi int) ([]blocks.Block, bool) {
	if c.dir == "" {
		return nil, false
	}
	data, err := os.ReadFile(c.path(c.key(raw, page, dpi)))
	if err != nil {
		return nil, false
	}
	var out []cachedBlock
	if err := json.Unmarshal(data, &out); err != nil {
		// A damaged entry is dropped: it is a cache, not a record.
		return nil, false
	}
	bs := make([]blocks.Block, 0, len(out))
	for _, b := range out {
		bs = append(bs, blocks.Block{Lines: b.Lines})
	}
	return bs, len(bs) > 0
}

// save keeps the blocks of a page. Failures are not reported: reading is what
// the person is waiting for, not the cache.
func (c *ocrCache) save(raw []byte, page int, dpi int, bs []blocks.Block) {
	if c.dir == "" {
		return
	}
	out := make([]cachedBlock, 0, len(bs))
	for _, b := range bs {
		out = append(out, cachedBlock{Lines: b.Lines})
	}
	data, err := json.Marshal(out)
	if err != nil {
		return
	}
	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return
	}
	path := c.path(c.key(raw, page, dpi))
	part := path + ".part"
	if err := os.WriteFile(part, data, 0o644); err != nil {
		return
	}
	_ = os.Rename(part, path)
}

func (c *ocrCache) path(key string) string { return filepath.Join(c.dir, key+".json") }

// cachedBlock is what one block needs to be restored: its lines, which is all a
// paragraph is made of here. The box is not kept - it is not used for a page.
type cachedBlock struct {
	Lines []string `json:"lines"`
}
