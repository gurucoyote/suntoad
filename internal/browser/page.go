// Package browser turns an address into readable lines: it fetches or reads
// the page, lays it out at the terminal's width, and takes the text out of
// the paint stream with the text layer. Links keep their target, so a line
// knows what following it means.
//
// This is the part between the network and the screen; drawing and keys live
// in cmd/st.
package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/go-webengine/engine"
	"github.com/go-webengine/engine/dom"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/docread"
	"github.com/gurucoyote/suntoad/internal/mdhtml"
	"github.com/gurucoyote/suntoad/internal/urltext"
	"github.com/gurucoyote/suntoad/nav"
	"github.com/gurucoyote/suntoad/profile"
	"github.com/gurucoyote/suntoad/textlayer"
)

// pxPerCol is how wide one terminal column is in device pixels, and
// layoutHeight how tall a terminal page is laid out.
//
// pxPerCol is an estimate, not a measurement: at the default 16px font a
// proportional face averages about eight pixels a character, so the layout
// wraps to roughly the columns asked for. A page in a wide face wraps a
// little early, one in a narrow face a little late; against a real terminal
// this is the first number to correct.
var (
	pxPerCol     = 8.0
	layoutHeight = 20000.0
)

// WebAddress turns what a visitor typed into something loadable: an address
// without a scheme gets https, unless it names a file that is there. Typing
// ":example.com" has to work as well as ":open example.com".
func WebAddress(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || IsURL(s) || strings.HasPrefix(s, "file://") {
		return s
	}
	// A path on disk wins, so local files keep working.
	if _, err := os.Stat(s); err == nil {
		return s
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "./") || strings.HasPrefix(s, "../") {
		return s
	}
	head := s
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		head = s[:i]
	}
	if strings.Contains(head, ".") {
		return "https://" + s
	}
	return s
}

// Source is the HTML the page was fetched as, before any script ran. A page
// the browser built itself (the history) has none.
func (p *Page) Source() string { return p.html }

// BaseURL is the address the source's relative links are resolved against.
func (p *Page) BaseURL() string { return p.baseURL }

// LinkRef is a target found in a line.
type LinkRef struct {
	Col  int    // rune index in the line's text where the link starts
	Text string // the link's text as laid out
	Href string // absolute target
}

// Line is one line as the terminal shows it.
type Line struct {
	Text      string
	Heading   int // 1..6 for a heading, 0 otherwise
	Links     []LinkRef
	Field     int    // index into Page.Fields when this line shows a field, else -1
	ListStart bool   // the first line of a list
	Image     string // absolute address of the picture when this line is an image
}

// Page is a loaded document: its lines, and the source they came from, so a
// resize can lay it out again without fetching it again.
type Page struct {
	URL    string // the address as the visitor sees it
	Title  string
	Lines  []Line
	Fields []Field
	Forms  []Form
	Target string    // what to load to get here again: a path or a URL
	Nav    nav.Index // headings, list starts, links and fields by line
	Built  bool      // made by the browser itself (the history), not fetched
	// Src is the source of a local text or Markdown file, line by line, for the
	// editor; nil for everything else (a fetched page, a PDF, a DOCX).
	Src *Source
	// display is the view the page is shown in (read, md, html); the zero value
	// is the read view.
	display Display
	// More reads the next pages of a scanned document and puts what has been
	// read so far into the page's HTML. It is nil when nothing is left to read;
	// the caller lays the page out again afterwards (suntoad-ehc).
	More func(ctx context.Context, log func(string)) (int, error)

	html string
	// article is the page cut down to its article: what the reading view shows
	// when it is asked for (DisplayArticle).
	article string
	baseURL string
	root    *dom.Node     // the tree the page rendered into
	mdLinks []mdhtml.Link // links of a Markdown page, attached after layout
	log     func(string)  // where a slow reader reports progress; may be nil
	cols    int
}

// IsURL reports whether the target is one the session fetches, rather than a
// file to read.
func IsURL(target string) bool {
	return strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://")
}

// Load fetches or reads the target and turns it into lines that fit cols
// columns.
//
// A file is laid out from its own directory, so relative images and links
// resolve; a URL is fetched with the session, which keeps the cookies.
// HTML is the source the page was built from: the bytes the server sent, or the
// HTML a reader produced from a PDF or a Word file. It is what the document
// builders (pdfdoc, docx, epub) put into the file, so a headless run can offer
// the same document as the screen does (--pdf, suntoad-6ao).
func (p *Page) HTML() string { return p.html }

func Load(ctx context.Context, s *fetch.Session, target string, cols int) (*Page, error) {
	return LoadWith(ctx, s, target, cols, nil)
}

// LoadWith is Load with a place to report progress. Reading a scanned PDF takes
// seconds per page; without a line on the way a terminal looks dead while it
// works. log may be nil.
func LoadWith(ctx context.Context, s *fetch.Session, target string, cols int, log func(string)) (*Page, error) {
	target = WebAddress(target)
	p := &Page{Target: target, log: log}
	// A page can take seconds to arrive and more to be laid out, and a terminal
	// that shows nothing in that time looks broken. Every phase says that it
	// started; the last line says how long the whole thing took (suntoad-3yu).
	say := func(msg string) {
		if log != nil {
			log(msg)
		}
	}
	start := time.Now()
	say("loading " + target)
	if IsURL(target) && isDOCXName(target) {
		raw, final, err := s.GetRaw(ctx, target)
		if err != nil {
			return nil, err
		}
		say(fmt.Sprintf("fetched %d KB in %.1f s, reading the document", len(raw)/1024, time.Since(start).Seconds()))
		page, title, err := docxPage(raw)
		if err != nil {
			return nil, err
		}
		p.URL, p.baseURL, p.html, p.Title = final, final, page, title
	} else if IsURL(target) && isEPUBName(target) {
		// A book is a ZIP of XHTML chapters: the bytes go to the reader, its
		// HTML becomes the page.
		raw, final, err := s.GetRaw(ctx, target)
		if err != nil {
			return nil, err
		}
		say(fmt.Sprintf("fetched %d KB in %.1f s, reading the book", len(raw)/1024, time.Since(start).Seconds()))
		page, title, err := epubPage(raw)
		if err != nil {
			return nil, err
		}
		p.URL, p.baseURL, p.html, p.Title = final, final, page, title
	} else if IsURL(target) && isRTFName(target) {
		// RTF is text markup, not a page: the reader turns it into HTML, and the
		// rest of the way is the same as for a Markdown file.
		raw, final, err := s.GetRaw(ctx, target)
		if err != nil {
			return nil, err
		}
		say(fmt.Sprintf("fetched %d KB in %.1f s, reading the document", len(raw)/1024, time.Since(start).Seconds()))
		page, title, err := rtfPage(raw)
		if err != nil {
			return nil, err
		}
		p.URL, p.baseURL, p.html, p.Title = final, final, page, title
	} else if IsURL(target) && isPDFName(target) {
		// A PDF is not fetched as a page: its bytes go to the PDF reader, and
		// what the browser lays out is the HTML the reader builds from them.
		raw, final, err := s.GetRaw(ctx, target)
		if err != nil {
			return nil, err
		}
		say(fmt.Sprintf("fetched %d KB in %.1f s, reading the PDF", len(raw)/1024, time.Since(start).Seconds()))
		page, title, reader, err := pdfPage(ctx, raw, p.log)
		if err != nil {
			return nil, err
		}
		p.URL, p.baseURL, p.html, p.Title = final, final, page, title
		p.More = moreOf(p, reader)
	} else if IsURL(target) {
		doc, err := s.Get(ctx, target)
		if err != nil {
			return nil, err
		}
		p.URL, p.Title, p.html, p.baseURL = doc.URL, doc.Title, doc.HTML, doc.URL
		say(fmt.Sprintf("fetched %d KB in %.1f s", len(doc.HTML)/1024, time.Since(start).Seconds()))
	} else {
		path := strings.TrimPrefix(target, "file://")
		// A "#fragment" names a place inside the file, not part of its name.
		if i := strings.Index(path, "#"); i >= 0 {
			path = path[:i]
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		// A text file keeps its lines, whatever the layout makes of them: the
		// editor writes these lines back (suntoad-5ah.7).
		if EditableName(path) {
			p.Src = SplitSource(path, src)
		}
		dir := absPath(filepath.Dir(path))
		p.URL = "file://" + filepath.Join(dir, filepath.Base(path))
		p.html = string(src)
		p.baseURL = "file://" + dir + "/"
		// A local page loads its own images and stylesheets relative to its
		// directory; the engine needs to be told that directory.
		s.SetFileRoot(dir)
		// The same for a document beside it: a PDF is read from its bytes, not
		// laid out as text, and the name alone does not decide it.
		if looksLikePDF(src) || isPDFName(path) {
			page, title, reader, err := pdfPage(ctx, src, p.log)
			if err != nil {
				return nil, err
			}
			p.html = page
			p.Title = title
			p.More = moreOf(p, reader)
		} else if looksLikeDOCX(src) || isDOCXName(path) {
			page, title, err := docxPage(src)
			if err != nil {
				return nil, err
			}
			p.html = page
			p.Title = title
		} else if looksLikeRTF(src) || isRTFName(path) {
			page, title, err := rtfPage(src)
			if err != nil {
				return nil, err
			}
			p.html = page
			p.Title = title
		} else if looksLikeEPUB(src) || isEPUBName(path) {
			page, title, err := epubPage(src)
			if err != nil {
				return nil, err
			}
			p.html = page
			p.Title = title
		} else if docread.Detect(path, src) == docread.Transcript {
			// A stored agent conversation (a .jsonl of Claude Code) is read
			// into Markdown and laid out like any other document, so the jump
			// keys, the search and the filter view work without new code.
			format, page, _, err := docread.ToHTML(path, src, p.baseURL, "")
			if err != nil {
				return nil, err
			}
			say(fmt.Sprintf("read the %s, laying out the page", format.Name()))
			p.html = page
			if t := docTitle(page); t != "" {
				p.Title = t
			}
		} else if want := docread.PandocFormatOfExtension(path); want != "" {
			// A format we do not read ourselves: pandoc turns it into HTML, and
			// from there it is an ordinary document. It stays a fallback, so
			// nothing here depends on the program being installed - but without
			// it the file is named as unreadable instead of shown as raw bytes.
			pc := docread.PandocInUse()
			if !pc.Supports(want) {
				return nil, fmt.Errorf("%s: suntoad does not read %s, and pandoc is not available (install pandoc, or drop --no-pandoc)", filepath.Base(path), want)
			}
			say(fmt.Sprintf("reading %s with pandoc", want))
			page, err := pc.ToHTML(src, want)
			if err != nil {
				return nil, err
			}
			p.html = page
			if t := docTitle(page); t != "" {
				p.Title = t
			}
		}
	}
	// A local page carries its name in <title>, exactly like a fetched one; the
	// readers for PDF, DOCX, RTF and EPUB name it themselves, everything else
	// was left without one (suntoad-5k9: `st testdata/probe.html` showed no
	// title).
	if p.Title == "" && p.html != "" {
		if t := docTitle(p.html); t != "" {
			p.Title = t
		}
	}
	// A Markdown file becomes HTML first: after that step the page is an
	// ordinary document, so headings, lists and links carry the same keys.
	if mdhtml.IsMarkdownFile(target) || mdhtml.IsMarkdownFile(p.URL) {
		raw := []byte(p.html)
		converted, err := mdhtml.ConvertWithBase(raw, p.baseURL)
		if err != nil {
			return nil, err
		}
		p.html = string(converted)
		if t := mdhtml.FirstHeading(raw); t != "" {
			p.Title = t
		}
		// The engine keeps only http(s) links, so the Markdown links are
		// collected here and attached to the lines after layout.
		p.mdLinks = mdhtml.Links(raw, p.baseURL)
	}
	// The layout is one pass of the engine and costs what it costs: measured on
	// earthartsky.de/blog it was 9.6 s while the fetch took 0.18 s. So it says
	// that it starts, and how long it took.
	say("laying out the page, this can take a few seconds")
	if err := p.Relayout(ctx, s, cols); err != nil {
		return nil, err
	}
	say(fmt.Sprintf("ready in %.1f s: %d lines", time.Since(start).Seconds(), len(p.Lines)))
	return p, nil
}

// LoadHTML lays out HTML that came from somewhere else. The headless browser
// (cdp) hands over the DOM's HTML instead of the bytes the server sent, and from
// there the way is the same as for a fetched page: one layout, the same links
// and fields (suntoad-y29).
func LoadHTML(ctx context.Context, s *fetch.Session, base, html, title string, cols int, log func(string)) (*Page, error) {
	if strings.TrimSpace(html) == "" {
		return nil, fmt.Errorf("%s: nothing to lay out", base)
	}
	p := &Page{Target: base, URL: base, baseURL: base, html: html, Title: title, log: log}
	if p.Title == "" {
		if t := docTitle(html); t != "" {
			p.Title = t
		}
	}
	if err := p.Relayout(ctx, s, cols); err != nil {
		return nil, err
	}
	return p, nil
}

// Relayout lays the page out again for cols columns. Used on a terminal
// resize, so the text rewraps without fetching it again.
func (p *Page) Relayout(ctx context.Context, s *fetch.Session, cols int) error {
	if cols < 20 {
		cols = 20
	}
	p.cols = cols
	vp := image.Rect(0, 0, int(float64(cols)*pxPerCol+0.5), int(layoutHeight+0.5))
	e := s.Engine()

	// One tree, one script run. The live pass goes first: the page's scripts
	// mount their app and mutate the DOM, and that mutation is what the
	// visitor sees. The layout pass then runs with scripts OFF, so a script
	// that mounts an app on load cannot mount it a second time - measured on
	// todomvc.com/examples/vue, where two passes on one tree gave two h3, two
	// headers and two footers, and two separate trees gave an element index
	// whose geometry no longer matched the text.
	source := p.sourceWithStorage(s)
	if p.display == DisplayArticle && p.article != "" {
		source = p.article
	}
	root, err := dom.Parse(source)
	if err != nil {
		return err
	}
	doc := &engine.Document{URL: p.baseURL, Title: p.Title, Root: root, HTML: source}

	// The live document is here for one thing: the hit-test index, which is
	// the only place the engine names a form control with a rectangle
	// (measured 2026-11-19: the paint stream does not). Closing it at once
	// keeps no JS session alive.
	live, err := e.OpenDocument(ctx, doc, vp)
	if err != nil {
		return fmt.Errorf("element index of %s: %w", p.URL, err)
	}
	els := live.Elements()
	// What the page's own scripts wrote into localStorage goes back to the
	// profile, so the next run can hand it in before they run again.
	p.collectStorage(s, live)
	live.Close()

	wasNoJS := e.DisableJS
	e.DisableJS = true
	lay := e.LayoutDocument(ctx, doc, vp)
	e.DisableJS = wasNoJS
	if lay == nil {
		return fmt.Errorf("layout of %s came back empty", p.URL)
	}
	tl := textlayer.Record(lay)

	// Fields, labels and forms come from the same tree the index describes.
	fields, forms := fields(root, els, p.baseURL)
	placed, fields := buildLines(tl, fields, els, p.baseURL)
	sortFieldsByLine(fields)
	placed = readableAddresses(placed, cols)

	p.root = root
	p.Forms = forms
	p.Fields = fields
	p.Lines = placed
	p.attachMarkdownLinks()
	p.Nav = nav.Build(navLines(p.Lines, p.Fields))
	return nil
}

// readableAddresses makes an address on a line of its own readable: decoded and
// cut to the window with both ends kept, the link untouched. A reference in the
// Japanese Wikipedia stands as one long percent-encoded address; without this a
// reader hears numbers, and the line runs off the side (suntoad-7xu, measured
// 2026-12-01).
func readableAddresses(lines []Line, cols int) []Line {
	for i := range lines {
		if !urltext.IsURL(lines[i].Text) {
			continue
		}
		lines[i].Text = urltext.Display(lines[i].Text, cols)
	}
	return lines
}

// attachMarkdownLinks puts the Markdown document's links onto the lines, in
// reading order. A link the layout already carries (http and https survive
// the engine) is left alone, so nothing appears twice; a link whose text the
// layout broke or rewrote is skipped rather than placed at a guess.
func (p *Page) attachMarkdownLinks() {
	if len(p.mdLinks) == 0 {
		return
	}
	for _, lk := range p.mdLinks {
		if lk.Text == "" || lk.Href == "" || p.linkPresent(lk) {
			continue
		}
		for i := 0; i < len(p.Lines); i++ {
			col := runeIndex(p.Lines[i].Text, lk.Text)
			if col < 0 {
				continue
			}
			p.Lines[i].Links = append(p.Lines[i].Links, LinkRef{Col: col, Text: lk.Text, Href: lk.Href})
			break
		}
	}
	for i := range p.Lines {
		links := p.Lines[i].Links
		sort.SliceStable(links, func(a, b int) bool { return links[a].Col < links[b].Col })
	}
}

// linkPresent reports whether the layout already carries this link.
func (p *Page) linkPresent(lk mdhtml.Link) bool {
	for _, l := range p.Lines {
		for _, have := range l.Links {
			if have.Href == lk.Href && have.Text == lk.Text {
				return true
			}
		}
	}
	return false
}

// runeIndex is strings.Index in runes, which is what a column is here.
func runeIndex(line, sub string) int {
	before, _, ok := strings.Cut(line, sub)
	if !ok {
		return -1
	}
	return len([]rune(before))
}

// Submit sends the form that holds f, with f's current value in it, and
// returns the answer as a new page. This is what a search box needs: type,
// press the submit, get the result list.
func (p *Page) Submit(ctx context.Context, s *fetch.Session, f *Field) (*Page, error) {
	if f.Form < 0 || f.Form >= len(p.Forms) {
		return nil, fmt.Errorf("field %q belongs to no form", f.Label)
	}
	form := p.Forms[f.Form]
	// What the form would send on its own: every successful control, hidden
	// inputs included (a token is exactly the control a browser must not
	// drop), then what the visitor changed on top of it.
	vals := url.Values{}
	for k, v := range form.Values {
		vals[k] = append([]string(nil), v...)
	}
	for i := range p.Fields {
		other := &p.Fields[i]
		if other.Form != f.Form || other.Name == "" {
			continue
		}
		switch other.Type {
		case "checkbox":
			if other.Value == "on" {
				vals.Set(other.Name, "on")
			} else {
				vals.Del(other.Name)
			}
		case "multiselect":
			vals.Del(other.Name)
			for _, v := range other.ChosenValues() {
				vals.Add(other.Name, v)
			}
		case "file":
			// A file does not travel in the values: it needs its own part,
			// which makes the whole request multipart (suntoad-p39).
		case "submit", "button":
			// only the pressed button is sent, and only if it carries one
		default:
			v := other.Value
			if other.send != "" {
				v = other.send
			}
			vals.Set(other.Name, v)
		}
	}
	if f.Type == "submit" || f.Type == "button" {
		if f.Name != "" {
			vals.Set(f.Name, f.Value)
		}
	}

	files, err := p.uploadFiles(f)
	if err != nil {
		return nil, err
	}

	var doc *engine.Document
	if form.Method == "POST" {
		if len(files) > 0 {
			doc, err = s.PostMultipart(ctx, form.Action, vals, files)
		} else {
			doc, err = s.Post(ctx, form.Action, vals)
		}
	} else {
		u, perr := url.Parse(form.Action)
		if perr != nil {
			return nil, perr
		}
		q := u.Query()
		maps.Copy(q, vals)
		u.RawQuery = q.Encode()
		doc, err = s.Get(ctx, u.String())
	}
	if err != nil {
		return nil, err
	}
	np := &Page{URL: doc.URL, Title: doc.Title, Target: doc.URL, html: doc.HTML, baseURL: doc.URL}
	if err := np.Relayout(ctx, s, p.cols); err != nil {
		return nil, err
	}
	return np, nil
}

// uploadFiles reads the files the visitor picked for this form, so a form with a
// file input goes as multipart. A GET form cannot carry a file; that is said, not
// silently dropped.
func (p *Page) uploadFiles(f *Field) ([]fetch.File, error) {
	var out []fetch.File
	for i := range p.Fields {
		other := &p.Fields[i]
		if other.Form != f.Form || other.Type != "file" || other.Path == "" {
			continue
		}
		data, err := os.ReadFile(other.Path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", other.Path, err)
		}
		out = append(out, fetch.File{
			Field: other.Name,
			Name:  filepath.Base(other.Path),
			Data:  data,
		})
	}
	return out, nil
}

// navLines describes the display lines for the jump index: what the reading
// keys need to know, and nothing of the browser.
func navLines(lines []Line, fields []Field) []nav.Line {
	out := make([]nav.Line, len(lines))
	for i, l := range lines {
		out[i] = nav.Line{
			Heading:   l.Heading,
			ListStart: l.ListStart,
			Links:     len(l.Links),
			Field:     isEditField(l, fields),
		}
	}
	return out
}

// isEditField says whether a line holds something the visitor types in. A
// button is not an edit field: the E key belongs to what a screen reader's
// "edit field" means, and a button sends the form, it does not take text.
func isEditField(l Line, fields []Field) bool {
	if l.Field < 0 || l.Field >= len(fields) {
		return false
	}
	switch fields[l.Field].Type {
	case "submit", "button":
		return false
	}
	return true
}

// FieldAt returns the field shown on a display line, if any.
func (p *Page) FieldAt(line int) *Field {
	if line < 0 || line >= len(p.Lines) {
		return nil
	}
	i := p.Lines[line].Field
	if i < 0 || i >= len(p.Fields) {
		return nil
	}
	return &p.Fields[i]
}

// SetField rewrites a field's value as it shows in the page. The DOM keeps the
// old value: what gets sent is built from the form's values at submit time,
// and setValues below puts this in.
func (p *Page) SetField(f *Field, value string) {
	f.Value = value
	if f.Line >= 0 && f.Line < len(p.Lines) {
		p.Lines[f.Line].Text = fieldText(*f)
	}
}

// SetChoices sets which options a multi select sends. Indexes outside the list
// are ignored, so a stale choice cannot make the form send nothing at all.
func (p *Page) SetChoices(f *Field, idx []int) {
	var keep []int
	for _, i := range idx {
		if i >= 0 && i < len(f.Options) {
			keep = append(keep, i)
		}
	}
	f.Chosen = keep
	if f.Line >= 0 && f.Line < len(p.Lines) {
		p.Lines[f.Line].Text = fieldText(*f)
	}
}

// SetFile names the file a file input sends. The path stays outside the page
// text - it is about this machine, not about the document - but the line says
// which file it is, so a reader hears what will go out.
func (p *Page) SetFile(f *Field, path string) {
	f.Path = path
	if f.Line >= 0 && f.Line < len(p.Lines) {
		p.Lines[f.Line].Text = fieldText(*f)
	}
}

// Runes returns the lines as the viewer wants them.
func (p *Page) Runes() [][]rune {
	out := make([][]rune, len(p.Lines))
	for i, l := range p.Lines {
		out[i] = []rune(l.Text)
	}
	return out
}

func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}

// sourceWithStorage is the page's HTML with the profile's stored values
// injected as a script at the top of the document, so the page's own scripts
// find them. Without a store the HTML is untouched.
func (p *Page) sourceWithStorage(s *fetch.Session) string {
	st := s.Store()
	if st == nil {
		return p.html
	}
	origin := profile.OriginOf(p.URL)
	if origin == "" {
		return p.html
	}
	script := st.Prelude(origin)
	if script == "" {
		return p.html
	}
	tag := "<script>" + script + "</script>"
	lower := strings.ToLower(p.html)
	for _, anchor := range []string{"<head>", "<head ", "<html>", "<html "} {
		if i := strings.Index(lower, anchor); i >= 0 {
			// Insert after the opening tag's ">" so attributes stay intact.
			if j := strings.Index(p.html[i:], ">"); j >= 0 {
				at := i + j + 1
				return p.html[:at] + tag + p.html[at:]
			}
		}
	}
	return tag + p.html
}

// collectStorage reads the page's localStorage out of the live session and
// hands it to the store. Silent on purpose: a page without storage, or with
// a session that refuses the eval, is not an error for the browser.
func (p *Page) collectStorage(s *fetch.Session, live *engine.LiveDocument) {
	st := s.Store()
	if st == nil {
		return
	}
	origin := profile.OriginOf(p.URL)
	if origin == "" {
		return
	}
	raw, err := live.Eval(profile.DumpScript)
	if err != nil {
		return
	}
	str, ok := raw.(string)
	if !ok {
		return
	}
	var values map[string]string
	if err := json.Unmarshal([]byte(str), &values); err != nil {
		return
	}
	st.SetStorage(origin, values)
}

// moreOf ties a scan reader to a page: reading more replaces the page's HTML with
// what has been read so far, and the reader disappears once nothing is left.
func moreOf(p *Page, reader *scanReader) func(ctx context.Context, log func(string)) (int, error) {
	if reader == nil {
		return nil
	}
	return func(ctx context.Context, log func(string)) (int, error) {
		n, err := reader.Read(ctx, NextPages, log)
		if err != nil {
			return n, err
		}
		p.html = reader.HTML()
		if reader.Remaining() == 0 {
			p.More = nil
		}
		return n, nil
	}
}
