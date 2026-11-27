package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"suntoad/internal/render/cdp"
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
var cdpCommands = []string{"b", "bd", "bn", "bp", "buffers", "cdp", "e", "help", "hist", "ls", "onew", "open", "puffer", "q", "quit", "r", "reload", "saveDocx", "saveHtml", "savePdf", "tb", "trail", "w", "y"}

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
			r.msg = "Adresse fehlt: :e https://…"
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
			r.msg = "welche Nummer? :hist zeigt den Verlauf mit Nummern"
			return
		}
		r.goTo(n - 1)
	case "w", "y":
		if arg == "" {
			r.msg = "Dateiname fehlt: :w seite.txt"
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
		r.msg = fmt.Sprintf("unbekannter Befehl %q - :help zeigt die Liste", name)
	}
}

// askCDP is :cdp in the reading screen: our own browser takes the same address,
// with its buffers, history and commands. Asking for "cdp on" says the headless
// browser is already reading.
func (r *cdpReader) askCDP(arg string) {
	switch strings.TrimSpace(arg) {
	case "", "off":
		if r.url == "" {
			r.msg = "keine Adresse zum Weitergeben"
			return
		}
		r.switchTo = "engine"
		r.quitNow = true
	case "on":
		r.msg = "der Kopflose Browser liest schon"
	default:
		r.msg = "cdp, cdp on oder cdp off"
	}
}

// openURL reads another address and remembers the way here.
func (r *cdpReader) openURL(url string) {
	if r.url != "" && r.url != url {
		r.trail = append(r.trail, trailEntry{url: r.url, title: r.title})
	}
	r.busy("lade " + url)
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
		r.msg = "nichts zu laden - :e URL"
		return
	}
	r.busy("lade neu: " + r.url)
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
		lines = append(lines, cdp.Line{Text: fmt.Sprintf("%d. %s - %s (hier)", len(r.trail)+1, name, r.url)})
	}
	if len(lines) == 0 {
		r.msg = "der Verlauf ist leer"
		return
	}
	texts := make([]string, 0, len(lines))
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	r.setLines(texts)
	r.msg = "Verlauf - :tb 2 geht dorthin, u einen Schritt zurück"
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
	r.msg = fmt.Sprintf("%d Zeilen nach %s geschrieben", len(r.view.Lines), path)
}

// showHelp puts the keys and commands on screen.
func (r *cdpReader) showHelp() {
	help := []string{
		"CDP-Lesebildschirm - Tasten",
		"",
		"j k Pfeile: zeilenweise, Space b: seitenweise",
		"g G: Anfang Ende, 0 $: Zeilenanfang -ende",
		"/: Suche, n N: nächster vorheriger Treffer",
		"Enter: Link folgen, Knopf drücken, Feld ändern",
		"S: das Formular des Feldes absenden",
		"u: einen Schritt zurück, v: alle gelesenen Seiten (Enter öffnet)",
		":cdp: zurück in den eigenen Browser",
		"q: Ende",
		"",
		"Befehle (Doppelpunkt)",
		"",
		":e URL      eine Adresse lesen",
		":r          dieselbe Seite neu laden",
		":ls         die offenen Puffer",
		":b 2        zu Puffer 2",
		":w DATEI    den Text auf dem Schirm speichern",
		":onew URL   eine Seite in einem neuen Puffer",
		":bn :bp     einen Puffer weiter oder zurück",
		":bd         den Puffer schließen",
		":hist       der Verlauf dieses Puffers, :tb 2 dorthin",
		":savePdf F  ein getaggtes PDF der Seite sichern",
		":saveHtml F den Quelltext der Seite nach dem Skript sichern",
		":saveDocx F ein Word-Dokument der Seite sichern",
		":cdp        der eigene Browser übernimmt die Seite",
		":help       diese Seite",
		"",
		"Was hier fehlt: Puffer, mehrere Seiten, :save als PDF/HTML.",
		"Dafür `st -renderer=engine` - der Browser mit allen Befehlen.",
	}
	r.setLines(help)
	r.helpOnly = true
	r.msg = "Hilfe"
}
