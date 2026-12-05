package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// An agent can answer with a picture instead of text. A blind reader cannot
// look at it, so st does two things: it stores the bytes where the profile
// keeps its files, and it says one line with path and size. From there the
// reader decides what to do with it - describe it, or hand it to someone.
// A description is NEVER produced on its own: it costs tokens, and st does not
// spend the reader's money on a guess (Martin, 2026-12-03).

// imageLine is the one line a picture becomes: path and size, nothing to read
// aloud twice.
func imageLine(path string, size int) string {
	if size <= 0 {
		return "Image: " + path
	}
	return fmt.Sprintf("Image: %s, %s", path, sizeText(size))
}

// sizeText is a size a person can hear: bytes small, kilobytes and megabytes
// otherwise.
func sizeText(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

// isImageLine says a block is the line of a picture, so following prose starts
// its own block instead of growing onto it.
func isImageLine(text string) bool {
	return strings.HasPrefix(text, "Image: ")
}

// saveImage writes the bytes an agent sent into dir and returns the path and
// the size. The name is the hash of the content, so the same picture twice
// costs one file and a repeated chunk does not fill the disk.
func saveImage(dir, data, mime string) (string, int, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(data))
	if err != nil {
		// Some agents leave the padding off.
		raw, err = base64.RawStdEncoding.DecodeString(strings.TrimSpace(data))
		if err != nil {
			return "", 0, fmt.Errorf("Bilddaten: %w", err)
		}
	}
	sum := sha256.Sum256(raw)
	path := filepath.Join(dir, hex.EncodeToString(sum[:12])+imageExtFor(mime))
	if st, err := os.Stat(path); err == nil {
		return path, int(st.Size()), nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, err
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return "", 0, err
	}
	return path, len(raw), nil
}

// imageExtFor turns a media type into a file extension; unknown types keep .bin
// so nobody believes a name they cannot check.
func imageExtFor(mime string) string {
	switch strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0])) {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/avif":
		return ".avif"
	case "image/svg+xml":
		return ".svg"
	case "image/bmp":
		return ".bmp"
	}
	return ".bin"
}

// uriPath turns the file URI an agent points at into a path. Anything that is
// not a local file is returned as it came, because it may be a link worth
// reading.
func uriPath(uri string) string {
	if !strings.HasPrefix(uri, "file://") {
		return uri
	}
	u, err := url.Parse(uri)
	if err != nil || u.Path == "" {
		return strings.TrimPrefix(uri, "file://")
	}
	return u.Path
}
