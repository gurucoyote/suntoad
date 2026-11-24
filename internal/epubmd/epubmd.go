// Package epubmd reads an EPUB into HTML.
//
// An EPUB is a ZIP whose parts point at each other: META-INF/container.xml names
// the package document, the package document lists the chapters in its manifest
// and orders them in its spine. The spine is the book; a reader that sorts file
// names instead gets the chapters in whatever order the author's tool happened to
// save them.
//
// The chapters themselves are XHTML, so a book is read as HTML directly: a
// table keeps its head row, a nested list stays nested, and nothing has to be
// guessed back from Markdown. Taken from /root/akmesh/internal/epubmd; the
// Markdown path stayed there and is not needed here (suntoad-2g7.7).
package epubmd

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Convert returns the Markdown of an EPUB book. Chapters are joined by a blank
// line, in the order the package declares them.
func bodyOf(xhtml string) string {
	start := strings.Index(strings.ToLower(xhtml), "<body")
	if start < 0 {
		// A fragment without <body> is already what we want.
		return xhtml
	}
	open := strings.Index(xhtml[start:], ">")
	if open < 0 {
		return xhtml
	}
	rest := xhtml[start+open+1:]
	if end := strings.Index(strings.ToLower(rest), "</body>"); end >= 0 {
		return rest[:end]
	}
	return rest
}

// collapseTableWhitespace removes the source whitespace between cells.
//
// goldmark writes every cell of a table on a line of its own. The HTML converter
// keeps that whitespace, and a table row then arrives as "Name \n  | Ort" - one
// cell per line with a hanging pipe. Inside a table the whitespace is not text,
// so it is removed before the conversion; everywhere else it stays, because a
// source line break between two words is a space a reader may want.
func rootFilePath(files map[string]*zip.File) (string, error) {
	body, err := readFile(files, "META-INF/container.xml")
	if err != nil {
		return "", errors.New("no META-INF/container.xml: this zip is not an EPUB")
	}
	var c container
	if err := xml.Unmarshal(body, &c); err != nil {
		return "", fmt.Errorf("container.xml: %w", err)
	}
	for _, rf := range c.Rootfiles {
		if rf.FullPath != "" {
			return rf.FullPath, nil
		}
	}
	return "", errors.New("container.xml names no package document")
}

// readFile returns the content of one part.
func readFile(files map[string]*zip.File, name string) ([]byte, error) {
	f, ok := files[name]
	if !ok {
		return nil, fmt.Errorf("part %s is missing", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

type container struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type item struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

type packageDoc struct {
	Metadata struct {
		Title    string `xml:"title"`
		Language string `xml:"language"`
	} `xml:"metadata"`
	Manifest struct {
		Items []item `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		ItemRefs []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}
