package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// dirEntry is one row of a dialog: a directory or a file the row opens.
type dirEntry struct {
	path  string
	name  string
	isDir bool
}

// dialog is the page a dialog put in front (:open, :fzopen) together with what
// each row means, so Enter resolves the row without parsing its text
// (suntoad-5ah.5).
type dialog struct {
	page *browser.Page
	rows []*dirEntry
}

// fzIgnoreDirs keeps a walk over a big tree short; the list is vannevar's.
var fzIgnoreDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true,
	"dist": true, "target": true, ".svn": true, ".cache": true,
}

// readDirEntries lists dir: directories first, then files, each alphabetically
// and case-insensitively.
func readDirEntries(dir string) []dirEntry {
	raw, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]dirEntry, 0, len(raw))
	for _, e := range raw {
		out = append(out, dirEntry{
			path:  filepath.Join(dir, e.Name()),
			name:  e.Name(),
			isDir: e.IsDir(),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].isDir != out[j].isDir {
			return out[i].isDir
		}
		return strings.ToLower(out[i].name) < strings.ToLower(out[j].name)
	})
	return out
}

// parentOf is the directory one level up, and false at the file system root.
func parentOf(dir string) (string, bool) {
	parent := filepath.Dir(dir)
	if parent == dir {
		return "", false
	}
	return parent, true
}

// baseDir is where :open and :fzopen start: the directory of a local page, and
// the working directory for a web page.
func (a *app) baseDir() string {
	if path := localPath(a.page.URL); path != "" {
		return filepath.Dir(path)
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

// showOpenDir puts the file browser for dir in front (:open without an
// address). Every row is a line, Enter opens a directory or a file.
func (a *app) showOpenDir(dir string) {
	dir = filepath.Clean(dir)
	ents := readDirEntries(dir)
	items := make([]browser.ListItem, 0, len(ents)+2)
	rows := make([]*dirEntry, 0, len(ents)+2)

	items = append(items, browser.ListItem{Text: "Verzeichnis: " + dir})
	rows = append(rows, nil)
	if parent, ok := parentOf(dir); ok {
		items = append(items, browser.ListItem{Text: "..  (eine Ebene hoch)"})
		rows = append(rows, &dirEntry{path: parent, name: "..", isDir: true})
	}
	if len(ents) == 0 {
		items = append(items, browser.ListItem{Text: "(leer oder nicht lesbar)"})
		rows = append(rows, nil)
	}
	for i := range ents {
		text := ents[i].name
		if ents[i].isDir {
			text += "/"
		}
		items = append(items, browser.ListItem{Text: text})
		rows = append(rows, &ents[i])
	}

	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(browser.ListPage("Öffnen", items))
	a.dlg = &dialog{page: a.page, rows: rows}
	// The cursor starts on the first real row, not on the heading.
	a.view.CursorRow = min(1, len(items)-1)
	a.view.EnsureBounds()
	a.msg = fmt.Sprintf("%s - Enter öffnet, Esc schließt", dir)
}

// showFuzzy lists every file under the base directory whose relative path has
// the query as a case-insensitive subsequence (:fzopen). 200 results, 20000
// entries visited, vannevar's limits.
func (a *app) showFuzzy(query string) {
	const maxResults, maxDocs = 200, 20000
	root := a.baseDir()
	rel, capped := fzWalk(root, query, maxResults, maxDocs)
	if len(rel) == 0 {
		a.msg = fmt.Sprintf("keine Treffer für %q unter %s", query, root)
		return
	}
	items := make([]browser.ListItem, 0, len(rel))
	rows := make([]*dirEntry, 0, len(rel))
	for _, r := range rel {
		items = append(items, browser.ListItem{Text: r})
		rows = append(rows, &dirEntry{path: filepath.Join(root, filepath.FromSlash(r)), name: r})
	}
	a.pushHist(entry{page: a.page, row: a.view.CursorRow})
	a.fwd = nil
	a.setPage(browser.ListPage("Fuzzy: "+query, items))
	a.dlg = &dialog{page: a.page, rows: rows}
	a.msg = fmt.Sprintf("%d Treffer unter %s - Enter öffnet, Esc schließt", len(rel), root)
	if capped {
		a.msg = fmt.Sprintf("%d Treffer (Suche abgebrochen) unter %s", len(rel), root)
	}
}

// fzWalk walks root and returns the relative paths that match query, skipping
// the ignored directories, symlinks and non-regular files.
func fzWalk(root, query string, maxResults, maxDocs int) (paths []string, capped bool) {
	if root == "" {
		root = "."
	}
	seen := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if seen >= maxDocs {
			capped = true
			return fs.SkipAll
		}
		seen++
		if path != root && d.IsDir() {
			if fzIgnoreDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		if path == root || d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if !fuzzySubsequence(rel, query) {
			return nil
		}
		paths = append(paths, rel)
		if len(paths) >= maxResults {
			return fs.SkipAll
		}
		return nil
	})
	return paths, capped
}

// fuzzySubsequence reports whether needle appears in haystack in order, ignoring
// case. An empty needle matches everything.
func fuzzySubsequence(haystack, needle string) bool {
	if needle == "" {
		return true
	}
	need := []rune(strings.ToLower(needle))
	i := 0
	for _, r := range strings.ToLower(haystack) {
		if i < len(need) && r == need[i] {
			i++
			if i == len(need) {
				return true
			}
		}
	}
	return false
}

// dialogEnter is Enter on a dialog row: a directory goes deeper, a file loads
// through the same reader as :open (so a PDF, DOCX or EPUB opens too).
func (a *app) dialogEnter(ctx context.Context) error {
	d := a.dlg
	row := a.view.CursorRow
	if d == nil || row < 0 || row >= len(d.rows) {
		return nil
	}
	e := d.rows[row]
	if e == nil {
		a.msg = "this line opens nothing"
		return nil
	}
	if e.isDir {
		a.showOpenDir(e.path)
		return nil
	}
	a.dlg = nil
	return a.open(ctx, e.path)
}
