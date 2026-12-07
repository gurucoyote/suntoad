// Package docout writes a document to a file: PDF, DOCX or HTML.
//
// Why it exists: the same walk - take the markup, make a file name out of the
// title and the address, add the suffix, build the file, say what was built -
// stood three times in cmd/st, with three copies of the file naming and three
// messages (docs/design/ui-schichten.md). Here it stands once, and cmd/st only
// decides which page or file goes in.
//
// The writers themselves stay where they are: internal/pdfdoc, internal/docx and
// internal/epub take HTML as bytes and know nothing of this package.
package docout

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/doc"
	"github.com/gurucoyote/suntoad/internal/docx"
	"github.com/gurucoyote/suntoad/internal/pdfdoc"
	"github.com/gurucoyote/suntoad/internal/webfonts"
)

// Result says what was written, in the words the status line shows.
type Result struct {
	// Path is the file, absolute.
	Path string
	// Message is one line for the reader: what was built, where, and how big.
	Message string
	// Glyphs and Links are the PDF's numbers, zero for the other formats.
	Glyphs, Links int
	// PDFUA says whether the file really claims PDF/UA-1 (only when it was asked
	// for), so a caller can report the measurement instead of the request.
	PDFUA bool
	// Bytes is the size of the written file.
	Bytes int64
	// Took is how long the build took.
	Took time.Duration
}

// PDF builds a tagged PDF. The markup is the live DOM for a page and the
// converted text for a file, so a script-built page becomes a document here too.
func PDF(ctx context.Context, d doc.Document, name string) (Result, error) {
	opts := pdfdoc.Options{Tagged: true, Chrome: pdfdoc.Chrome{Header: true, Footer: true}}
	return PDFWith(ctx, d, name, opts, "")
}

// PDFWith is PDF with the furniture flags the command line offers (--bare, --ua,
// --tag=false, --lang) and with the folder pictures resolve against; an empty
// fileRoot means the folder the PDF is written to.
func PDFWith(ctx context.Context, d doc.Document, name string, opts pdfdoc.Options, fileRoot string) (Result, error) {
	path := Name(d, name, ".pdf")
	if fileRoot == "" {
		fileRoot = filepath.Dir(path)
	}
	start := time.Now()
	stats, took, err := pdfdoc.BuildHTML(d.HTML, d.Base, fileRoot, d.Title, path, opts)
	if err != nil {
		return Result{Path: path}, err
	}
	size := fileSize(path)
	return Result{
		Path:    path,
		Message: fmt.Sprintf("%s: %d Zeichen, %d Verweise, %.1f s - getaggt", path, stats.Glyphs, stats.Links, took.Seconds()),
		Glyphs:  stats.Glyphs, Links: stats.Links, PDFUA: stats.PDFUA,
		Bytes: size, Took: time.Since(start),
	}, nil
}

// DOCX builds a Word document; the pictures are fetched on the way, and a Google
// font named by the page is embedded together with its licence conditions.
func DOCX(ctx context.Context, d doc.Document, name string) (Result, error) {
	path := Name(d, name, ".docx")
	out, err := os.Create(path)
	if err != nil {
		return Result{Path: path}, err
	}
	defer out.Close()
	sess := fetch.New()
	ua := sess.Engine().UserAgent
	load := func(u string) ([]byte, error) { return loadImage(sess.Client(), ua, u) }
	var fonts []webfonts.Family
	note := ""
	if fam := webfonts.Detect(d.HTML); fam != "" {
		g := webfonts.Google{Client: sess.Client()}
		if f, err := g.Fetch(ctx, fam); err == nil {
			fonts = append(fonts, f)
		} else {
			// A family that is not on Google's server (a system font from the
			// page's own CSS) cannot be embedded; the error would only be noise.
			note = " (Schrift " + fam + " nicht eingebettet)"
		}
	}
	if err := docx.FromHTMLFonts(out, d.HTML, d.Base, load, fonts); err != nil {
		return Result{Path: path}, fmt.Errorf("kein docx: %w", err)
	}
	if info, err := out.Stat(); err == nil {
		return Result{
			Path:    path,
			Message: fmt.Sprintf("%s: %d KB geschrieben%s", path, info.Size()/1024, note),
			Bytes:   info.Size(),
		}, nil
	}
	return Result{Path: path, Message: path + " geschrieben" + note}, nil
}

// HTMLFile writes the markup as it stands, so a script-built page can be looked
// at or fed to another tool.
func HTMLFile(_ context.Context, d doc.Document, name string) (Result, error) {
	path := Name(d, name, ".html")
	if err := os.WriteFile(path, d.HTML, 0o644); err != nil {
		return Result{Path: path}, err
	}
	return Result{
		Path:    path,
		Message: fmt.Sprintf("%d KB nach %s geschrieben", len(d.HTML)/1024, path),
		Bytes:   int64(len(d.HTML)),
	}, nil
}

// Name is the file a save writes: the name given if there is one, otherwise one
// made from the title, with the suffix added when it is missing. The path is
// absolute, so the status line can say where the file is.
func Name(d doc.Document, name, suffix string) string {
	if strings.TrimSpace(name) == "" {
		name = FileName(d.Title, d.Base, suffix)
	}
	if !strings.HasSuffix(strings.ToLower(name), suffix) {
		name += suffix
	}
	if filepath.IsAbs(name) {
		return name
	}
	wd, err := os.Getwd()
	if err != nil {
		return name
	}
	return filepath.Join(wd, name)
}

// FileName makes a file name out of a title, because a title with slashes or
// colons in it is not a file name. Without a title the address speaks: its last
// path segment, or its host when the path is empty.
func FileName(title, base, suffix string) string {
	name := strings.TrimSpace(title)
	if name == "" {
		u, err := url.Parse(base)
		if err == nil && u.Host != "" {
			name = u.Host + strings.TrimSuffix(u.Path, "/")
		} else {
			name = strings.TrimSuffix(strings.TrimSuffix(base, "/"), "/index.html")
		}
	}
	var b strings.Builder
	for _, ch := range name {
		switch ch {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', '\n', '\t':
			b.WriteRune('-')
		default:
			b.WriteRune(ch)
		}
	}
	clean := strings.Trim(strings.TrimSpace(b.String()), "-")
	if clean == "" {
		clean = "seite"
	}
	if len([]rune(clean)) > 80 {
		clean = string([]rune(clean)[:80])
	}
	return clean + suffix
}

func fileSize(path string) int64 {
	if info, err := os.Stat(path); err == nil {
		return info.Size()
	}
	return 0
}

// loadImage reads the bytes behind an image address: a data: URL carries them, a
// file: URL points at them, and anything else is fetched with the session's
// client, so an embedded picture needs the same cookies the page did.
func loadImage(client *http.Client, userAgent, raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "data":
		_, data, ok := strings.Cut(u.Opaque, ",")
		if !ok {
			return nil, errors.New("data-URL ohne Komma")
		}
		if strings.Contains(u.Opaque, ";base64") {
			return base64.StdEncoding.DecodeString(data)
		}
		return []byte(data), nil
	case "file":
		return os.ReadFile(u.Path)
	case "http", "https":
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		// Wikimedia (and others) answer 403 to a client without a name; the page
		// was fetched with the session's own agent, the picture has to introduce
		// itself the same way.
		if userAgent != "" {
			req.Header.Set("User-Agent", userAgent)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("image %s: %s", raw, resp.Status)
		}
		return io.ReadAll(resp.Body)
	}
	return nil, fmt.Errorf("image %s: unsupported address", raw)
}
