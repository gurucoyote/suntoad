package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gurucoyote/suntoad/internal/render/cdp"
)

// trailEntry is one place the reading screen has been.
type trailEntry struct {
	url   string
	title string
}

// Our commands are the ones that make sense while reading: go somewhere, come
// back, look again, save the text, leave. What is deliberately absent is what
// needs the browser around it - buffers, tabs, history of several pages,
// converting documents. The engine screen has those (suntoad-6ao.5 is the rest
// of this list).
var cdpCommands = []string{"b", "bd", "bn", "bp", "buffers", "cdp", "e", "help", "hist", "ls", "onew", "open", "q", "quit", "r", "reload", "saveDocx", "saveHtml", "savePdf", "tb", "trail", "w", "y"}

// command runs one line typed after the colon.
func (r *cdpReader) command(line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	name, arg := line, ""
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		name, arg = line[:i], strings.TrimSpace(line[i+1:])
	}
	r.cmdHist = append(r.cmdHist, line)
	// Buffers first: :ls, :b, :bn, :bp, :onew, :bd.
	if r.buffersIn(name, arg) {
		return
	}
	switch name {
	case "q", "quit":
		r.quitNow = true
	case "e", "open":
		if arg == "" {
			r.msg = "address missing: :e https://…"
			return
		}
		r.openURL(arg)
	case "r", "reload":
		r.reload()
	case "hist", "trail":
		r.listTrail()
	case "tb":
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 {
			r.msg = "which number? :hist shows the history with numbers"
			return
		}
		r.goTo(n - 1)
	case "w", "y":
		if arg == "" {
			r.msg = "file name missing: :w page.txt"
			return
		}
		r.saveText(arg)
	case "cdp":
		r.askCDP(arg)
	case "savePdf", "savepdf":
		r.savePDF(arg)
	case "saveHtml", "savehtml":
		r.saveHTMLFile(arg)
	case "saveDocx", "savedocx":
		r.saveDOCX(arg)
	case "help":
		r.showHelp()
	default:
		r.msg = fmt.Sprintf("unknown command %q - :help shows the list", name)
	}
}

// askCDP is :cdp in the reading screen: our own browser takes the same address,
// with its buffers, history and commands. Asking for "cdp on" says the headless
// browser is already reading.
func (r *cdpReader) askCDP(arg string) {
	switch strings.TrimSpace(arg) {
	case "", "off":
		if r.url == "" {
			r.msg = "no address to hand over"
			return
		}
		r.switchTo = "engine"
		r.quitNow = true
	case "on":
		r.msg = "the headless browser is already reading"
	default:
		r.msg = "cdp, cdp on or cdp off"
	}
}

// openURL reads another address and remembers the way here.
func (r *cdpReader) openURL(url string) {
	if r.url != "" && r.url != url {
		r.trail = append(r.trail, trailEntry{url: r.url, title: r.title})
	}
	r.busy("loading " + url)
	if err := r.source.Navigate(r.ctx, url); err != nil {
		r.msg = err.Error()
		return
	}
	r.afterLoad(url)
}

// reload reads the same address again: a page that changed, or a field that was
// sent and came back empty.
func (r *cdpReader) reload() {
	if r.url == "" {
		r.msg = "nothing to load - :e URL"
		return
	}
	r.busy("loading again: " + r.url)
	if err := r.source.Navigate(r.ctx, r.url); err != nil {
		r.msg = err.Error()
		return
	}
	r.afterLoad(r.url)
}

// listTrail shows the way here as lines with numbers, so :b N can pick one.
func (r *cdpReader) listTrail() {
	lines := make([]cdp.Line, 0, len(r.trail)+1)
	for i, e := range r.trail {
		name := e.title
		if name == "" {
			name = e.url
		}
		lines = append(lines, cdp.Line{Text: fmt.Sprintf("%d. %s - %s", i+1, name, e.url)})
	}
	if r.url != "" {
		name := r.title
		if name == "" {
			name = r.url
		}
		lines = append(lines, cdp.Line{Text: fmt.Sprintf("%d. %s - %s (here)", len(r.trail)+1, name, r.url)})
	}
	if len(lines) == 0 {
		r.msg = "the history is empty"
		return
	}
	texts := make([]string, 0, len(lines))
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	r.setLines(texts)
	r.msg = "history - :tb 2 goes there, u one step back"
}

// saveText writes what is on screen to a file, as plain text: the reading
// engine's output as text, which is what a screenreader user wants to keep.
func (r *cdpReader) saveText(name string) {
	var b strings.Builder
	for _, l := range r.view.Lines {
		b.WriteString(string(l))
		b.WriteString("\n")
	}
	path := name
	if !filepath.IsAbs(path) {
		if wd, err := os.Getwd(); err == nil {
			path = filepath.Join(wd, path)
		}
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		r.msg = err.Error()
		return
	}
	r.msg = fmt.Sprintf("%d lines written to %s", len(r.view.Lines), path)
}

// showHelp puts the keys and commands on screen.
func (r *cdpReader) showHelp() {
	help := []string{
		"CDP reading screen - keys",
		"",
		"j k arrows: line by line, Space b: page by page",
		"g G: start end, 0 $: line start -end",
		"/: search, n N: next previous match",
		"Enter: follow link, press button, change field",
		"S: submit the form of the field",
		"u: one step back, v: all pages read (Enter opens)",
		":cdp: back to your own browser",
		"q: quit",
		"",
		"Commands (colon)",
		"",
		":e URL      read an address",
		":r          load the same page again",
		":ls         the open buffers",
		":b 2        to buffer 2",
		":w FILE    save the text on screen",
		":onew URL   a page in a new buffer",
		":bn :bp     one buffer on or back",
		":bd         close the buffer",
		":hist       the history of this buffer, :tb 2 there",
		":savePdf F  save a tagged PDF of the page",
		":saveHtml F save the source of the page after the script",
		":saveDocx F save a Word document of the page",
		":cdp        your own browser takes over the page",
		":help       this page",
		"",
		"What is missing here: buffers, several pages, :save as PDF/HTML.",
		"For that use `st --renderer=engine` - the browser with all commands.",
	}
	r.setLines(help)
	r.helpOnly = true
	r.msg = "Help"
}
