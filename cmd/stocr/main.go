// Command stocr turns a scan - a picture or a PDF without text - into a PDF
// whose words a reader can find and speak.
//
//	stocr [--dpi 300] [--visible] [--pages 1-5] input out.pdf
//
// The page keeps its picture and gets the recognised text on top of it as an
// invisible layer. Nothing is retyped, nothing is dropped: a word the
// recognition misreads is wrong, but a word it misses is simply not there, so
// the picture stays the ground truth.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"image"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gurucoyote/suntoad/internal/ocr/blocks"
	"github.com/gurucoyote/suntoad/internal/ocr/engine"
	"github.com/gurucoyote/suntoad/internal/ocr/imgx"
	ocrmodels "github.com/gurucoyote/suntoad/internal/ocr/models"
	"github.com/gurucoyote/suntoad/internal/ocr/pdfpage"
	"github.com/gurucoyote/suntoad/internal/ocr/textpdf"
	"github.com/gurucoyote/suntoad/internal/webfonts"
)

func main() {
	dpi := flag.Float64("dpi", pdfpage.DefaultDPI, "resolution for pages taken from a PDF")
	visible := flag.Bool("visible", false, "draw the recognised text instead of hiding it (for checking placement)")
	pages := flag.String("pages", "", "pages of a PDF to read, e.g. 1-5 or 3 (empty = all)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: stocr [--dpi 300] [--visible] [--pages 1-5] input out.pdf")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 2 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), flag.Arg(1), *dpi, *visible, *pages); err != nil {
		fmt.Fprintf(os.Stderr, "stocr: %v\n", err)
		os.Exit(1)
	}
}

func run(input, output string, dpi float64, visible bool, pageRange string) error {
	src, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	imgs, err := pageImages(src, dpi, pageRange)
	if err != nil {
		return err
	}
	say("%d page(s) to read", len(imgs))

	// The models first: without them the recognition fails after the pages are
	// already rastered, and the rastering is the slow part.
	dir, err := ocrmodels.Dir()
	if err != nil {
		return err
	}
	if err := ocrmodels.Check(dir); err != nil {
		return err
	}
	eng, err := engine.Open(engine.Config{
		DetPath:  dir + "/det_small.onnx",
		RecPath:  dir + "/rec_small.onnx",
		DictPath: dir + "/dict_small.txt",
	})
	if err != nil {
		return fmt.Errorf("models in %s: %w", dir, err)
	}

	opts := blocks.DefaultOptions()
	out := make([]textpdf.Page, len(imgs))
	for i, img := range imgs {
		b, err := blocks.Analyse(engineRead(eng), imgx.FromImage(img), opts)
		if err != nil {
			return fmt.Errorf("page %d: %w", i+1, err)
		}
		lines := 0
		for _, bl := range b {
			lines += len(bl.Lines)
		}
		say("page %d of %d: %d block(s), %d line(s)", i+1, len(imgs), len(b), lines)
		out[i] = textpdf.Page{Image: img, Blocks: b}
	}

	// Through a temporary file: a half-written PDF that looks like a document
	// would be read by a person before anyone notices.
	tmp := output + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	// The fallback face is fetched when a line needs it, not before: a scan of
	// Latin text never pays for a Chinese typeface.
	// One face per script, fetched the first time a character of that script
	// appears: a scan of Latin text fetches nothing, a page with one Chinese
	// character fetches one face and keeps the rest of the line in the embedded
	// one (suntoad-dkj).
	fallback := func(missing []rune) ([]byte, string, error) {
		if len(missing) == 0 {
			return nil, "", fmt.Errorf("stocr: no character given for a fallback face")
		}
		script := webfonts.ScriptOf(missing[0])
		face, ok := ocrmodels.FaceForScript(script)
		if !ok {
			return nil, "", fmt.Errorf("stocr: no face kept for script %q", script)
		}
		dir, err := ocrmodels.Dir()
		if err != nil {
			return nil, "", err
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		ttf, err := ocrmodels.EnsureFace(ctx, dir, face, func(msg string) { say("%s", msg) })
		return ttf, face.Label, err
	}
	report, err := textpdf.Write(f, out, textpdf.Options{DPI: dpi, Visible: visible, Fallback: fallback})
	if err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	// The font cannot carry every script. Saying so is the difference between a
	// page with a gap and a page nobody knows has one (suntoad-dkj).
	if msg := report.String(); msg != "" {
		say("%s", msg)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, output); err != nil {
		return err
	}
	say("%s geschrieben", output)
	return nil
}

// engineRead adapts the engine to the block reader: blocks.Analyse wants only
// the lines of a picture.
func engineRead(e *engine.Engine) blocks.ReadFunc {
	return func(img image.Image) ([]engine.Line, error) {
		return e.Lines(img)
	}
}

// pageImages gives the pictures to read: the pages of a PDF, or the single
// picture of an image file.
func pageImages(src []byte, dpi float64, pageRange string) ([]image.Image, error) {
	if !bytes.HasPrefix(src, []byte("%PDF")) {
		img, _, err := image.Decode(bytes.NewReader(src))
		if err != nil {
			return nil, fmt.Errorf("not a picture and not a PDF: %w", err)
		}
		return []image.Image{img}, nil
	}
	count, err := pdfpage.Count(src)
	if err != nil {
		return nil, err
	}
	first, last, err := parsePages(pageRange, count)
	if err != nil {
		return nil, err
	}
	var out []image.Image
	for p := first; p <= last; p++ {
		img, err := pdfpage.Render(src, p, dpi)
		if err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, nil
}

// parsePages reads "1-5", "3" or "" for every page.
func parsePages(s string, count int) (int, int, error) {
	if s == "" {
		return 1, count, nil
	}
	parts := strings.SplitN(s, "-", 2)
	first, err := strconv.Atoi(parts[0])
	if err != nil || first < 1 {
		return 0, 0, fmt.Errorf("page range %q is not a number", s)
	}
	last := first
	if len(parts) == 2 {
		if parts[1] == "" {
			last = count
		} else if last, err = strconv.Atoi(parts[1]); err != nil {
			return 0, 0, fmt.Errorf("page range %q has no end", s)
		}
	}
	if first > count || last > count || last < first {
		return 0, 0, fmt.Errorf("page range %q does not fit a document of %d page(s)", s, count)
	}
	return first, last, nil
}

// say is the progress line: short, on stderr, one per page. The person in front
// of the screen hears where the work is, and stdout stays free.
func say(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
}
