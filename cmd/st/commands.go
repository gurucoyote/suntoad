package main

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
	"strconv"
	"strings"
	"time"

	"suntoad/internal/browser"
	"suntoad/internal/docx"
	"suntoad/internal/epub"
	"suntoad/internal/pdfdoc"
	"suntoad/internal/webfonts"
)

// command runs a line typed after ':'. It is deliberately small: open, the
// history, saving, help and quit. Anything more would rebuild a shell inside
// the browser, and vannevar already is the other half of that pair.
func (a *app) command(ctx context.Context, line string) (done bool, err error) {
	// A multi-line prompt sends what was typed, which ends in a newline; a
	// command name must not carry it.
	line = strings.TrimSpace(line)
	line = strings.TrimSpace(line)
	if line == "" {
		return false, nil
	}
	// In a live conversation ':' is the message to the agent; a leading '!'
	// keeps the browser's own commands reachable (suntoad-ai-live).
	if a.live != nil && !strings.HasPrefix(line, "!") {
		// ":focus" is the one command that works without the '!': Martin asks
		// for it by that name, and a message that is exactly this word is far
		// less likely than the wish for a quiet page (Martin, 04.12.).
		if name, rest := splitCommand(line); name == "focus" || name == "fokus" {
			a.setFocus(rest)
			return false, nil
		}
		a.liveSend(line)
		return false, nil
	}
	if a.live != nil {
		line = strings.TrimSpace(strings.TrimPrefix(line, "!"))
		if line == "" {
			return false, nil
		}
	}
	name, rest := splitCommand(line)
	// The way a buffer reads is decided before the rest: it is a property of
	// the buffer, not a jump out of the program (suntoad-y29).
	if name == "focus" || name == "fokus" {
		a.setFocus(rest)
		return false, nil
	}
	if name == "cdp" {
		a.askCDP(rest)
		return false, nil
	}
	// A shell buffer: external programs, their output as the page.
	if name == "sh" || name == "shell" || name == "bash" || name == "term" || name == "terminal" {
		a.shellCommand(ctx, rest)
		return false, nil
	}
	// :jobs and :fg belong to a shell buffer: what is stopped, and back to it.
	if (name == "jobs" || name == "auftraege") && a.wayOf() == "shell" {
		a.shellJobs(ctx)
		return false, nil
	}
	if name == "fg" && a.wayOf() == "shell" {
		job, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(rest, "%")))
		a.resumeShell(ctx, a.bufs[a.cur], job)
		return false, nil
	}
	// In a shell buffer ':!' hands the rest to the shell, as in vim
	// (suntoad-shell); every other command of ours keeps working.
	if a.wayOf() == "shell" && strings.HasPrefix(line, "!") {
		a.shellRun(ctx, strings.TrimSpace(strings.TrimPrefix(line, "!")))
		return false, nil
	}
	switch name {
	case "sitzungen", "sessions", "liste":
		// A harness name picks whose list to show; without one it is the list
		// of the harness running here.
		if rest != "" {
			h, dest := rest, ""
			if i := strings.IndexByte(rest, '@'); i > 0 {
				h, dest = rest[:i], rest[i+1:]
			}
			a.aiPicker(h, dest, a.pageWidth(), false)
			return false, nil
		}
		a.sessionsOfLive(a.pageWidth())
		return false, nil
	case "live", "gespraech", "conversation":
		// A new conversation in a new buffer: the running one keeps going
		// behind its own buffer (suntoad-multi).
		if rest == "" {
			a.msg = ":live braucht ein Harness, etwa :live hermes oder :live lait"
			return false, nil
		}
		a.startLive(rest, "", a.pageWidth())
		return false, nil
	case "fortsetzen", "weiter", "continue":
		a.continueSession(a.pageWidth())
		return false, nil
	case "q", "quit":
		// While editing, :q leaves the editor and keeps the browser running.
		if a.edit != nil {
			a.edit.dirty = false
			a.leaveEdit()
			return false, nil
		}
		return true, nil
	case "o", "op", "ope", "open":
		if rest == "" {
			// No address: the file browser for the directory of the page.
			a.showOpenDir(a.baseDir())
			return false, nil
		}
		if fi, err := os.Stat(rest); err == nil && fi.IsDir() {
			a.showOpenDir(rest)
			return false, nil
		}
		return false, a.openCommand(ctx, rest)
	case "fzopen", "fz", "fuzzy":
		a.showFuzzy(rest)
		return false, nil
	case "r", "reload", "e", "edit":
		return false, a.reload(ctx)
	case "rh", "rmh", "removehistory":
		return false, a.clearHistory()
	case "p", "prev", "previous":
		return false, a.stepHistory(ctx, rest, -1)
	case "n", "next":
		return false, a.stepHistory(ctx, rest, 1)
	case "savehtml", "sh":
		return false, a.saveHTML(rest)
	case "savepdf", "sp":
		return false, a.savePDF(rest)
	case "savedocx", "sd":
		return false, a.saveDocx(rest)
	case "saveepub", "se":
		return false, a.saveEpub(rest)
	case "saveimage", "si":
		return false, a.saveImage(rest)
	case "display", "ansicht", "view":
		if rest == "" {
			// Bare :display walks the views, so one word shows what there is.
			return false, a.setDisplay(ctx, (a.page.Display()+1)%4)
		}
		d, ok := browser.ParseDisplay(rest)
		if !ok {
			a.msg = "unbekannte Ansicht: " + rest + " - read, md, html, artikel"
			return false, nil
		}
		return false, a.setDisplay(ctx, d)
	case "links", "linkliste":
		a.showLinks()
		return false, nil
	case "felder", "fields", "formulare":
		a.showFields()
		return false, nil
	case "s", "position", "goto":
		a.gotoLine(rest)
		return false, nil
	case "ls", "buffers", "puffer":
		a.showBuffers()
		return false, nil
	case "b", "buffer":
		if rest == "" {
			a.showBuffers()
			return false, nil
		}
		if i, ok := a.bufferByName(rest); ok {
			a.switchTo(i)
			return false, nil
		}
		a.msg = "keinen Puffer " + rest + " - :ls zeigt die Liste"
		return false, nil
	case "bn":
		a.switchTo((a.cur + 1) % max(len(a.bufs), 1))
		return false, nil
	case "bp":
		a.switchTo((a.cur - 1 + max(len(a.bufs), 1)) % max(len(a.bufs), 1))
		return false, nil
	case "onew", "onewtab", "newbuffer":
		if rest == "" {
			a.msg = "wohin? :onew <adresse>"
			return false, nil
		}
		return false, a.openInNewBuffer(ctx, rest)
	case "fv", "filter":
		a.showFilter(rest, searchLiteral)
		return false, nil
	case "fvr":
		a.showFilter(rest, searchRegex)
		return false, nil
	case "fvf":
		a.showFilter(rest, searchFuzzy)
		return false, nil
	case "fc", "filterctx":
		n, err := strconv.Atoi(rest)
		if err != nil {
			a.msg = "wie viele Zeilen? :fc <n>"
			return false, nil
		}
		a.setFilterCtx(n)
		return false, nil
	case "fzs", "fuzzysearch":
		if rest == "" {
			a.searchPrompt(1, searchFuzzy)
			return false, nil
		}
		a.searchTerm(rest, 1, searchFuzzy)
		return false, nil
	case "w", "write":
		if a.edit == nil {
			a.msg = ":w schreibt nur im Editor - i beginnt zu bearbeiten"
			return false, nil
		}
		return false, a.writeFile(rest)
	case "y", "yank":
		return false, a.yankToFile(rest)
	case "pandoc":
		a.pandocStatus(strings.TrimSpace(rest) == "alle" || strings.TrimSpace(rest) == "full")
		return false, nil
	case "pa", "paste":
		// :p is the previous page in this browser, so pasting to a file is :pa.
		return false, a.pasteToFile(rest)
	case "new", "neu":
		a.newFile(rest)
		return false, nil
	case "raw", "quelle", "source":
		a.toggleSource()
		return false, nil
	case "sl", "status", "meldungen":
		a.showMessages()
		return false, nil
	case "h", "help", "?":
		a.setPage(helpPage())
		return false, nil
	}
	// A reader who sits in a stored conversation types the message, not a
	// command - ":" opens the command line there, and the message mode only
	// exists in a running conversation. Say which one is missing instead of
	// "unknown command" (measured: Martin, 03.12.). The line fits the status
	// row: a help text that is cut off helps nobody.
	if a.storedAgentView() {
		a.msg = "Nachricht? Hier läuft kein Agent - :fortsetzen hängt ihn an"
		return false, nil
	}
	// No command by that name: an address on its own is enough, so ":example.com"
	// works the way ":open example.com" does.
	if looksLikeAddress(line) {
		return false, a.openCommand(ctx, line)
	}
	a.msg = "unbekannter Befehl: " + name + " - :help zeigt die Liste"
	return false, nil
}

// splitCommand takes the command word and the rest of the line.
func splitCommand(line string) (name, rest string) {
	line = strings.TrimSpace(line)
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		return strings.ToLower(line[:i]), strings.TrimSpace(line[i+1:])
	}
	return strings.ToLower(line), ""
}

// looksLikeAddress is the test for ":<url>" without a command word.
func looksLikeAddress(s string) bool {
	if strings.Contains(s, "://") || strings.HasPrefix(s, "www.") {
		return true
	}
	if strings.ContainsAny(s, " \t") {
		return false
	}
	// A dot in the first segment and no path separator at its start: a host.
	head := s
	if i := strings.IndexAny(s, "/"); i >= 0 {
		head = s[:i]
	}
	return strings.Contains(head, ".")
}

func (a *app) openCommand(ctx context.Context, target string) error {
	if err := a.open(ctx, target); err != nil {
		a.msg = err.Error()
	}
	return nil
}

// reload loads the page's own address again. The page keeps what it was
// loaded from in Target, so a form result reloads correctly only when that
// address reproduces it.
func (a *app) reload(ctx context.Context) error {
	if a.srcActive() && a.src.doc.Src != nil && a.src.doc.Src.Path != "" {
		// The source view has no address of its own: the file behind it is what
		// is reloaded (found in the acceptance, suntoad-5ah.10).
		return a.open(ctx, a.src.doc.Src.Path)
	}
	if a.page.Built {
		a.msg = "hier gibt es nichts nachzuladen"
		return nil
	}
	if err := a.open(ctx, a.page.Target); err != nil {
		a.msg = err.Error()
	}
	return nil
}

// clearHistory empties the profile's history, everything at once. When the
// history list is on screen it is rebuilt; the message about the old count
// stays the last word, so a rebuild cannot overwrite it.
func (a *app) clearHistory() error {
	if a.prof == nil {
		a.msg = "ohne Profil gibt es keinen Verlauf"
		return nil
	}
	n := len(a.prof.History())
	if n == 0 {
		a.msg = "der Verlauf ist leer"
		return nil
	}
	a.prof.ClearHistory()
	if err := a.prof.Save(); err != nil {
		a.msg = "Verlauf nicht gespeichert: " + err.Error()
		return nil
	}
	if a.page.Built {
		page, _ := a.historyPage()
		if page == nil {
			// An empty list still has to say so, or the old rows stay on screen.
			page = browser.ListPage("Verlauf", []browser.ListItem{{Text: "(der Verlauf ist leer)"}})
		}
		a.setPage(page)
		a.view.CursorRow = 0
	}
	a.msg = fmt.Sprintf("Verlauf gelöscht: %d Einträge", n)
	return nil
}

// stepHistory walks the pages of this session: :prev 3 is three steps back,
// :next 2 two steps forward - the same list B and F walk, with a count. The
// profile's list of visits stays what v shows; it is a record, not a cursor.
func (a *app) stepHistory(ctx context.Context, arg string, dir int) error {
	steps := 1
	if arg != "" {
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 {
			a.msg = "wie viele Schritte? :prev 2 oder :next 1"
			return nil
		}
		steps = n
	}
	done := 0
	for i := 0; i < steps; i++ {
		if dir < 0 {
			before := len(a.hist)
			if err := a.back(ctx); err != nil {
				return err
			}
			if len(a.hist) == before {
				break
			}
		} else {
			before := len(a.fwd)
			if err := a.forward(ctx); err != nil {
				return err
			}
			if len(a.fwd) == before {
				break
			}
		}
		done++
	}
	if done == 0 {
		if dir < 0 {
			a.msg = "keine Seite davor"
		} else {
			a.msg = "keine Seite danach"
		}
		return nil
	}
	if done < steps {
		a.msg = fmt.Sprintf("nur %d Schritte möglich", done)
	}
	return nil
}

// saveHTML writes the page's source, as fetched, to a file.
func (a *app) saveHTML(name string) error {
	if a.page.Built {
		a.msg = "diese Seite hat keinen Quelltext"
		return nil
	}
	file, err := saveName(name, a.suggestName(), ".html")
	if err != nil {
		a.msg = err.Error()
		return nil
	}
	if err := os.WriteFile(file, []byte(a.page.Source()), 0o644); err != nil {
		a.msg = "nicht gespeichert: " + err.Error()
		return nil
	}
	a.msg = "HTML gespeichert: " + file
	return nil
}

// saveDocx writes a .docx of the page. The source is the page's own HTML - a
// Markdown file is HTML by the time the page exists, so one path serves both.
// A page the browser built itself (the history list) has no source and says so,
// because a document of the browser's own list is not what the command means.
func (a *app) saveDocx(name string) error {
	if a.page.Built {
		a.msg = "diese Seite hat keinen Quelltext"
		return nil
	}
	file, err := saveName(name, a.suggestName(), ".docx")
	if err != nil {
		a.msg = err.Error()
		return nil
	}
	out, err := os.Create(file)
	if err != nil {
		a.msg = "kein docx: " + err.Error()
		return nil
	}
	defer out.Close()
	ua := a.sess.Engine().UserAgent
	load := func(u string) ([]byte, error) { return loadImage(a.sess.Client(), ua, u) }
	if err := docx.FromHTMLFonts(out, []byte(a.page.Source()), a.page.BaseURL(), load, a.pageFonts()); err != nil {
		a.msg = "kein docx: " + err.Error()
		return nil
	}
	a.msg = "docx gespeichert: " + file + a.fontNote
	return nil
}

// saveEpub writes the page as an EPUB 3 book: the same source as the docx, the
// page's pictures inside, and a table of contents from its headings.
func (a *app) saveEpub(name string) error {
	if a.page.Built {
		a.msg = "diese Seite hat keinen Quelltext"
		return nil
	}
	file, err := saveName(name, a.suggestName(), ".epub")
	if err != nil {
		a.msg = err.Error()
		return nil
	}
	out, err := os.Create(file)
	if err != nil {
		a.msg = "kein epub: " + err.Error()
		return nil
	}
	defer out.Close()
	ua := a.sess.Engine().UserAgent
	load := func(u string) ([]byte, error) { return loadImage(a.sess.Client(), ua, u) }
	meta := epub.Meta{Title: a.page.Title, Author: "suntoad", Fonts: a.pageFonts()}
	stats, err := epub.FromHTML(out, []byte(a.page.Source()), a.page.BaseURL(), meta, load)
	if err != nil {
		a.msg = "kein epub: " + err.Error()
		return nil
	}
	a.msg = fmt.Sprintf("epub gespeichert: %s (%d Bilder, %d Schriften)%s", file, stats.Images, stats.Fonts, a.fontNote)
	return nil
}

// savePDF writes a tagged PDF through the same code cmd/html2pdf uses.
func (a *app) savePDF(name string) error {
	if a.page.Built {
		a.msg = "diese Seite hat keinen Quelltext"
		return nil
	}
	file, err := saveName(name, a.suggestName(), ".pdf")
	if err != nil {
		a.msg = err.Error()
		return nil
	}
	tmp, err := os.CreateTemp("", "suntoad-*.html")
	if err != nil {
		a.msg = "kein Zwischenfile: " + err.Error()
		return nil
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(a.page.Source()); err != nil {
		tmp.Close()
		a.msg = "kein Zwischenfile: " + err.Error()
		return nil
	}
	tmp.Close()
	// The page carries a running title and "Seite N von M": on paper and in a
	// search that is how a reader knows where they are.
	stats, took, err := pdfdoc.BuildWith(tmpName, file, pdfdoc.Options{
		Tagged: true,
		Chrome: pdfdoc.Chrome{Header: true, Footer: true},
	})
	if err != nil {
		a.msg = "kein PDF: " + err.Error()
		return nil
	}
	a.msg = fmt.Sprintf("PDF gespeichert: %s (%d Glyphen, %d Links, %s)",
		file, stats.Glyphs, stats.Links, took.Round(time.Millisecond))
	return nil
}

// suggestName is a file name from the page title, so :savePdf without a name
// lands somewhere sensible instead of asking again.
func (a *app) suggestName() string {
	base := a.page.Title
	if base == "" {
		base = a.page.URL
		if i := strings.Index(base, "://"); i >= 0 {
			base = base[i+3:]
		}
	}
	return safeFileName(base)
}

// safeFileName makes the page's own words usable as a file name. A title like
// "TCP/IP" otherwise writes into a directory called TCP and leaves the file
// named "IP.pdf" somewhere else - the reader sees a saved page and finds it
// nowhere. Only the characters a file system refuses are replaced; the rest of
// the title stays as the page wrote it.
func safeFileName(base string) string {
	base = strings.NewReplacer(
		"/", "-", `\`, "-", ":", "-",
		`<`, "-", `>`, "-", `"`, "-", `|`, "-", "?", "-", "*", "-",
	).Replace(base)
	base = strings.Trim(base, " .")
	// A name of nothing but separators still has to be a name.
	if base == "" || base == strings.Repeat("-", len(base)) {
		return "seite"
	}
	return base
}

// saveName turns what was typed into a path: "~/" expanded, a bare name in
// the current directory, a directory kept as it is.
func saveName(typed, suggest, ext string) (string, error) {
	name := strings.TrimSpace(typed)
	if name == "" {
		name = suggest + ext
	} else if !strings.HasSuffix(strings.ToLower(name), ext) && filepath.Ext(name) == "" {
		name += ext
	}
	if strings.HasPrefix(name, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		name = filepath.Join(home, name[2:])
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	return abs, nil
}

// helpPage lists what the colon line takes, as a page of its own so it can be
// read with the same keys as everything else.
func helpPage() *browser.Page {
	rows := []string{
		"Befehle nach dem Doppelpunkt",
		"",
		":open <adresse>   oder einfach :<adresse> - eine Seite laden",
		":open            ohne Adresse der Dateibaum; Enter oeffnet, Esc schliesst",
		":fzopen <wort>   Dateien unter dem Verzeichnis fuzzy suchen und oeffnen",
		":fv [wort]       Filteransicht: nur Trefferzeilen, 3 Zeilen Kontext",
		":fvr [muster]    dasselbe mit regulaerem Ausdruck, :fvf fuzzy",
		":fc <n>          Kontextzeilen der Filteransicht (auch + und - dort)",
		":fzs [wort]      fuzzy im Dokument suchen (Backslash sucht Regex)",
		":raw             Quelltext der Datei zeigen (auch R)",
		":w [datei]       schreiben (i beginnt zu bearbeiten); :w >>datei anhaengen,",
		"                 :w !befehl gibt den Puffer an einen Befehl (fuehrt ihn aus!)",
		":new [datei]     neuer leerer Textpuffer",
		":y [a-z] datei   die Auswahl (V) in eine Datei schreiben",
		":pa [a-z] datei  ein Register an eine Datei anhaengen (p setzt im Editor ein)",
		":pandoc [alle]    ob pandoc da ist und welche Formate es liest",
		":cdp [on|off]     die Seite mit dem kopflosen Browser (obscura) lesen, oder",
		"                 zurueck in diesen; ohne Wort umschalten",
		":sh [befehl]      ein Shell-Puffer: externe Programme, ihre Ausgabe als Seite;",
		"                 in ihm fuehrt :!befehl aus ( cd X wechselt den Ordner )",
		":reload           die Seite neu laden (auch: r, :e)",
		":prev [n]         n Seiten zurück, wie B (Vorgabe 1)",
		":next [n]         n Seiten vor, wie F (Vorgabe 1)",
		":removeHistory    den Verlauf ganz löschen (auch: rh)",
		":saveHtml <datei>  den Quelltext der Seite sichern",
		":savePdf <datei>   ein getaggtes PDF der Seite sichern",
		":saveDocx <datei>  ein Word-Dokument der Seite sichern",
		":saveEpub <datei>  ein EPUB-Buch der Seite sichern",
		":saveImage DATEI  das Bild unter dem Cursor sichern (auch: si)",
		":display [read|md|html|artikel]  die Ansicht wechseln; ohne Wort der Reihe nach",
		":status           die letzten Statusmeldungen als Liste (auch: sl)",
		":focus [an|aus]   im Gespraech: nur die Unterhaltung zeigen oder alle Bloecke;",
		"                  ohne Wort umschalten. Andere Befehle im Gespraech mit '!' davor",
		":s <zeile>        zu einer Zeilennummer springen; ohne Zahl die Position",
		":ls               die Puffer als Liste (auch: buffers, puffer)",
		":links            alle Links der Seite mit Nummer (Enter springt hin)",
		":felder           alle Eingabefelder mit Nummer (Enter springt hin)",
		":b <nr|name>      zu einem Puffer wechseln; :bn und :bp blaettern",
		":onew <adresse>   eine Seite in einem neuen Puffer laden",
		"Shift-Enter       einen Link in einem neuen Puffer oeffnen",
		":help             diese Liste (auch: h)",
		":quit             beenden (auch: q)",
		"",
		"Ohne Dateinamen nehmen saveHtml, savePdf und saveDocx den Titel der Seite,",
		"saveImage nimmt den Dateinamen aus der Bildadresse.",
		"Links stehen im Word-Dokument als anklickbare Verweise.",
		"Tasten: v Verlauf, / und ? suchen, dd löscht eine Verlaufszeile, B und F blättern zurück und vor,",
		"r liest bei einem Scan die nächsten Seiten nach, o liest den Text im Bild der Zeile.",
		"",
		"read zeigt die Seite als Text (Vorgabe), md als Markdown, html als Quelltext.",
		"Springen (h/H, 1-6, l/L, Tab) und Suchen gelten in jeder Ansicht und finden,",
		"was dort steht - im Quelltext also auch <div und href.",
	}
	items := make([]browser.ListItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, browser.ListItem{Text: r})
	}
	return browser.ListPage("Befehle", items)
}

// saveImage writes the picture the cursor stands on. It needs no engine help:
// the page's "[Bild: ...]" line carries the absolute address (Line.Image), and
// the bytes come from the same loader the PDF and docx exports use, so cookies
// and User-Agent are the page's own.
func (a *app) saveImage(name string) error {
	row := a.view.CursorRow
	if row < 0 || row >= len(a.page.Lines) {
		a.msg = "hier ist kein Bild"
		return nil
	}
	src := a.page.Lines[row].Image
	if src == "" {
		a.msg = "hier ist kein Bild - erst auf eine Zeile \"[Bild: ...]\" stellen"
		return nil
	}
	data, err := loadImage(a.sess.Client(), a.sess.UserAgent(), src)
	if err != nil {
		a.msg = "nicht gespeichert: " + err.Error()
		return nil
	}
	// A directory as the argument means "into this directory, under the
	// picture's own name": saveName would otherwise glue the suffix onto the
	// path itself and write /tmp/bilddir/.png.
	if dir := strings.TrimSpace(name); dir != "" {
		if st, err := os.Stat(dir); (err == nil && st.IsDir()) || strings.HasSuffix(dir, "/") {
			name = filepath.Join(dir, imageSuggest(src))
		}
	}
	ext := imageExt(src)
	file, err := saveName(name, imageSuggest(src), ext)
	if err != nil {
		a.msg = err.Error()
		return nil
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		a.msg = "nicht gespeichert: " + err.Error()
		return nil
	}
	a.msg = fmt.Sprintf("Bild gespeichert: %s (%d Bytes)", file, len(data))
	return nil
}

// imageExt is the suffix a picture keeps: taken from its address, and png when
// the address says nothing, which is the common case for generated images.
func imageExt(src string) string {
	if u, err := url.Parse(src); err == nil {
		if e := strings.ToLower(filepath.Ext(u.Path)); e != "" && len(e) <= 5 {
			return e
		}
	}
	return ".png"
}

// imageSuggest is the file name the picture is saved under when none was typed.
func imageSuggest(src string) string {
	base := "bild"
	if u, err := url.Parse(src); err == nil {
		if b := filepath.Base(u.Path); b != "" && b != "/" && b != "." {
			base = strings.TrimSuffix(b, filepath.Ext(b))
		}
	}
	return base
}

// loadImage reads the bytes behind an image address: a data: URL carries them,
// a file: URL points at them, and anything else is fetched with the session's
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
		// Wikimedia (and others) answer 403 to a client without a name; the
		// page was fetched with the session's own agent, the picture has to
		// introduce itself the same way.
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
		return io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	default:
		return nil, fmt.Errorf("image %s: unknown scheme %q", raw, u.Scheme)
	}
}

// pageFonts is what the page asks to be set in, when it can be had: the family
// from its own stylesheet, fetched from Google Fonts and checked. A miss is not
// an error - nil means the bundled set, and the document still looks right.
func (a *app) pageFonts() []webfonts.Family {
	a.fontNote = ""
	name := webfonts.Detect([]byte(a.page.Source()))
	if name == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	g := webfonts.Google{Client: a.sess.Client()}
	fam, err := g.Fetch(ctx, name)
	if err != nil {
		// No reason to fail the save: the bundled set keeps the document
		// readable, and the note says why the page's own font is missing.
		a.fontNote = ", Schrift " + name + " nicht geholt - Lora genommen"
		return nil
	}
	lic := "Lizenz unbekannt"
	if len(fam.Faces) > 0 {
		lic = webfonts.NoticeOf(fam.Faces[0]).LicenseName()
	}
	a.fontNote = ", gesetzt in " + fam.Name + " (" + lic + ")"
	return webfonts.BookWith(fam)
}

// setDisplay switches the view. The lines come from the view, the cursor stays
// where it was as far as the new view has that line, and the jump index is built
// for the new lines - so h/H, 1-6, l/L and the search keep working, on what is
// now on the screen (suntoad-ra7).
func (a *app) setDisplay(ctx context.Context, d browser.Display) error {
	row := a.view.CursorRow
	cols, _ := a.scr.Size()
	if err := a.page.SetDisplay(d, a.sess, ctx, cols); err != nil {
		a.msg = err.Error()
		return nil
	}
	a.view.Lines = a.page.Runes()
	if len(a.view.Lines) == 0 {
		a.view.Lines = [][]rune{[]rune("")}
	}
	if row < len(a.view.Lines) {
		a.view.CursorRow = row
	} else {
		a.view.CursorRow = 0
	}
	a.view.EnsureBounds()
	a.msg = "Ansicht: " + d.String()
	return nil
}
