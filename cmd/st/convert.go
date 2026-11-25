package main

// The conversion commands. A document comes in, another format goes out, and
// the way there is the same code the browser reads with - one reader, not a
// second one for the command (suntoad-b23).
//
// The shape is deliberately small: any2<target>, input format guessed from the
// bytes. This is a tool for people, not a zoo of one command per pair.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"suntoad/internal/docread"
)

// convertCommand runs a conversion subcommand and reports whether the words on
// the command line were one.
func convertCommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "any2html":
		return any2htmlCommand(args[1:])
	}
	return false
}

// any2htmlCommand reads a document and writes its HTML. The HTML is the engine's
// own input, so this is also the way to see what a reader made of a file.
func any2htmlCommand(args []string) bool {
	out, inputs := splitFlags(args)
	if len(inputs) != 1 || hasOutFlag(args) && out == "" {
		any2htmlUsage()
		os.Exit(2)
	}
	path := inputs[0]
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "st: %v\n", err)
		os.Exit(1)
	}
	// Pictures can only be written when there is a file to write next to; on
	// stdout their description stands in, as in the browser.
	imagesDir := ""
	if out != "" {
		imagesDir = pictureDir(out)
	}
	format, page, images, err := docread.ToHTML(path, raw, docread.BaseFor(path), imagesDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "st: %s: %v\n", path, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "%s: %s -> HTML\n", path, format.Name())
	if out == "" {
		fmt.Print(page)
		return true
	}
	if err := os.WriteFile(out, []byte(page), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "st: %v\n", err)
		os.Exit(1)
	}
	if err := writePictures(imagesDir, images); err != nil {
		fmt.Fprintf(os.Stderr, "st: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "wrote %s\n", out)
	return true
}

func any2htmlUsage() {
	fmt.Fprintln(os.Stderr, "usage: st any2html [-o FILE] DOCUMENT")
	fmt.Fprintln(os.Stderr, "  DOCUMENT: PDF, EPUB, DOCX, RTF, Markdown or HTML; the format is read from the bytes")
	fmt.Fprintln(os.Stderr, "  without -o the HTML goes to stdout")
}

// hasOutFlag reports whether -o appears at all, so "st any2html -o" without a
// value is a usage error and not a silent write to stdout.
func hasOutFlag(args []string) bool {
	for _, a := range args {
		if a == "-o" || a == "--o" {
			return true
		}
	}
	return false
}

// splitFlags reads the few flags these commands have and returns them with the
// remaining arguments. Flags may stand before or after the file name: this is a
// tool for people, and a person writes "st any2html bericht.pdf -o b.html".
func splitFlags(args []string) (out string, rest []string) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o", "--o":
			if i+1 < len(args) {
				out = args[i+1]
				i++
			}
		default:
			rest = append(rest, args[i])
		}
	}
	return out, rest
}

// pictureDir is the folder the pictures of a document go into: next to the
// output, named after it, so two conversions do not overwrite each other.
func pictureDir(out string) string {
	base := strings.TrimSuffix(out, filepath.Ext(out))
	return base + "-bilder"
}

// writePictures puts the extracted pictures on disk. A picture without a name
// is skipped: it has no place in the HTML anyway.
func writePictures(dir string, images []docread.Image) error {
	if len(images) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, img := range images {
		if img.Name == "" {
			continue
		}
		name := filepath.Join(dir, filepath.Base(img.Name))
		if err := os.WriteFile(name, img.Data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
