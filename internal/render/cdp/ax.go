package cdp

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gurucoyote/suntoad/internal/ui/width"
	"github.com/gurucoyote/suntoad/internal/urltext"
)

// Line is one line of the page as the renderer read it: the text of one line
// box, with what it belongs to. It is deliberately poorer than the engine's
// line - no column, no colour - and carries the node id a key could point at.
type Line struct {
	Text  string
	Level int    // heading level 1..6, 0 for none
	Link  string // href of the first link on this line
	Links []LinkSpan
	List  bool // inside a list item
	Ref   int  // the element this line came from, valid as long as it is on the page
	Click bool // the element can be clicked (button, summary, link)
	// Field is set when the line is a form control, not text. A field is
	// something one types into, not something one reads.
	Field *Field
	// Row numbers the table row a cell belongs to, 0 outside a table. It keeps
	// the cells of two rows apart (suntoad-6ao.7).
	Row int
	// Tag is the element the line came from ("P", "LI", "H2"...). It decides
	// whether a blank line follows: paragraphs are separated, list items are a
	// list, not a row of paragraphs (suntoad-m0n).
	Tag string
}

// FieldKind says what a form control is.
type FieldKind string

const (
	FieldText     FieldKind = "text"
	FieldCheck    FieldKind = "checkbox"
	FieldRadio    FieldKind = "radio"
	FieldSelect   FieldKind = "select"
	FieldMulti    FieldKind = "multiselect"
	FieldFile     FieldKind = "file"
	FieldPassword FieldKind = "password"
	FieldOther    FieldKind = "other"
)

// Field is one form control with what it needs to be operated: its label, its
// current value, whether it is checked, and the ref that addresses it.
type Field struct {
	Kind    FieldKind
	Label   string
	Value   string
	Name    string
	Checked bool
	// Options are the choices of a select list, in order.
	Options []string
}

// LinkSpan is one link inside a line: the rune range it covers and where it
// leads. The range is what makes "Enter on this link" possible - the target can
// not be guessed from the text, it is remembered here.
type LinkSpan struct {
	Start int // rune offset in Line.Text, inclusive
	End   int // rune offset, exclusive
	Href  string
}

// LinkAt returns the link covering a column, or nil.
func (l Line) LinkAt(col int) *LinkSpan {
	for i := range l.Links {
		if col >= l.Links[i].Start && col < l.Links[i].End {
			return &l.Links[i]
		}
	}
	return nil
}

// axNode is the part of one accessibility node this package uses.
type axNode struct {
	NodeID     string                 `json:"nodeId"`
	Ignored    bool                   `json:"ignored"`
	ParentID   string                 `json:"parentId"`
	BackendID  int                    `json:"backendDOMNodeId"`
	Role       struct{ Value string } `json:"role"`
	Name       struct{ Value string } `json:"name"`
	Properties []axProperty           `json:"properties"`
}

// axValue is the value of an accessible property: {"type":"integer","value":3}.
type axValue struct {
	Value any `json:"value"`
}

// axProperty is one accessible property, e.g. the level of a heading.
type axProperty struct {
	Name  string  `json:"name"`
	Value axValue `json:"value"`
}

// roleOf is short for the role name.
func (n *axNode) role() string { return n.Role.Value }

// level is the heading level a node carries, 0 when it carries none.
func (n *axNode) level() int {
	for _, p := range n.Properties {
		if p.Name != "level" {
			continue
		}
		switch v := p.Value.Value.(type) {
		case float64:
			return int(v)
		case int:
			return v
		}
	}
	return 0
}

// linesFromTree builds the text lines from an accessibility tree.
//
// Two decisions were measured on 2026-11-27 and are the reason this is short:
// the tree carries the layout's line boxes as InlineTextBox nodes, so no
// wrapping happens here; and it carries the same text once more as StaticText
// (the whole paragraph), which would double every line. So InlineTextBox wins
// whenever there is one, and StaticText is only a fallback for pages whose
// engine reports no line boxes.
func linesFromTree(nodes []axNode, hrefs map[int]string) []Line {
	byID := make(map[string]*axNode, len(nodes))
	for i := range nodes {
		byID[nodes[i].NodeID] = &nodes[i]
	}
	haveBoxes := hasLineBoxes(nodes)
	out := make([]Line, 0, 128)
	for i := range nodes {
		n := &nodes[i]
		if n.Ignored {
			continue
		}
		role := n.role()
		if haveBoxes {
			if role != "InlineTextBox" {
				continue
			}
		} else if role != "StaticText" && role != "InlineTextBox" {
			continue
		}
		text := strings.TrimSpace(n.Name.Value)
		if text == "" {
			continue
		}
		line := Line{Text: text, Ref: n.BackendID}
		// Walk the parents once: heading level, link and list describe the
		// line as a whole, and the line box itself carries none of them.
		for id := n.ParentID; id != ""; {
			parent := byID[id]
			if parent == nil {
				break
			}
			switch parent.role() {
			case "heading":
				if line.Level == 0 {
					line.Level = parent.level()
					if line.Level == 0 {
						line.Level = 1
					}
				}
			case "link":
				if line.Link == "" && parent.BackendID != 0 {
					line.Link = hrefs[parent.BackendID]
				}
			case "listitem", "list":
				line.List = true
			}
			id = parent.ParentID
		}
		// A StaticText may hold a whole paragraph: keep its own line breaks.
		if !haveBoxes && strings.Contains(text, "\n") {
			for _, part := range strings.Split(text, "\n") {
				if part = strings.TrimSpace(part); part != "" {
					l := line
					l.Text = part
					out = append(out, l)
				}
			}
			continue
		}
		out = append(out, line)
	}
	return out
}

// hasLineBoxes says whether the tree carries layout line boxes. A freshly
// started browser has none until it has laid out once, which is why the caller
// forces a layout and asks again.
func hasLineBoxes(nodes []axNode) bool {
	for i := range nodes {
		if nodes[i].role() == "InlineTextBox" && strings.TrimSpace(nodes[i].Name.Value) != "" {
			return true
		}
	}
	return false
}

// hrefsFromDOM turns the DOM tree into backend node id -> href. One call for
// the whole page, because a query per link would cost a call per link.
func hrefsFromDOM(raw json.RawMessage) map[int]string {
	var doc struct {
		Root struct {
			Children []domNode `json:"children"`
			domNode
		} `json:"root"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	out := map[int]string{}
	var walk func(n domNode)
	walk = func(n domNode) {
		for i := 0; i < len(n.Attributes)-1; i += 2 {
			if n.Attributes[i] == "href" && n.BackendID != 0 {
				out[n.BackendID] = n.Attributes[i+1]
				break
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Root.domNode)
	for _, c := range doc.Root.Children {
		walk(c)
	}
	return out
}

// domNode is the part of a DOM node this package reads.
type domNode struct {
	NodeID     int       `json:"nodeId"`
	BackendID  int       `json:"backendNodeId"`
	NodeName   string    `json:"nodeName"`
	LocalName  string    `json:"localName"`
	Attributes []string  `json:"attributes"`
	Children   []domNode `json:"children"`
}

// Text is the page as one block, the way --plain prints it.
func Text(lines []Line) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

// describe says what one line is, for a message: "Überschrift 2", "Link", "".
func describe(l Line) string {
	var parts []string
	if l.Level > 0 {
		parts = append(parts, fmt.Sprintf("Überschrift %d", l.Level))
	}
	if l.Link != "" {
		parts = append(parts, "Link "+l.Link)
	}
	if l.List {
		parts = append(parts, "Liste")
	}
	return strings.Join(parts, ", ")
}

// piece is one wrapped line with the rune offset it starts at in its paragraph.
type piece struct {
	Text  string
	Start int
}

// wrapLines breaks paragraphs into lines of at most cols runes, and moves the
// link spans along so "Enter on this link" keeps working after the wrap. It is
// only needed where the browser reports no line boxes: Obscura does not
// (measured 2026-11-27: 0 InlineTextBox nodes on a Wikipedia page over 15 s,
// 1001 StaticText), Chrome does. The first piece keeps the heading level, all
// pieces keep the list they belong to.
func wrapLines(lines []Line, cols int) []Line {
	if cols <= 0 {
		return lines
	}
	lines = setTablesUpright(lines, cols)
	// An address gets a line of its own, in a readable form: decoded, and cut to
	// the window with both ends kept. A reader who does not want the address
	// hears the end of the line, skips to the next one and reads on - which only
	// works if no prose stands behind it (Martin, 2026-12-01).
	lines = isolateAddresses(lines, cols)
	out := make([]Line, 0, len(lines)+len(lines)/3)
	prevTag := ""
	for _, l := range lines {
		// A blank line between paragraphs, headings, quotes and preformatted
		// text: without it several paragraphs read as one block, and a
		// screenreader cannot hear where one ends (measured 2026-11-27).
		if blankBefore(prevTag, l.Tag) {
			out = append(out, Line{})
		}
		prevTag = l.Tag
		for i, p := range splitText(l.Text, cols) {
			nl := Line{Text: p.Text, List: l.List, Ref: l.Ref, Link: l.Link, Click: l.Click, Field: l.Field, Tag: l.Tag, Row: l.Row}
			if i == 0 {
				nl.Level = l.Level
			}
			nl.Links = shiftSpans(l.Links, p.Start, len([]rune(p.Text)))
			if nl.Link == "" && len(nl.Links) > 0 {
				nl.Link = nl.Links[0].Href
			}
			out = append(out, nl)
		}
	}
	return out
}

// isolateAddresses gives every address in a line its own line, in readable form.
// The link stays on it: the address that is followed is still the real one, only
// what stands in the text is shorter.
func isolateAddresses(lines []Line, cols int) []Line {
	out := make([]Line, 0, len(lines))
	for _, l := range lines {
		if !strings.Contains(l.Text, "http://") && !strings.Contains(l.Text, "https://") {
			out = append(out, l)
			continue
		}
		for _, seg := range segments(l.Text) {
			nl := l
			nl.Text = seg.Text
			if urltext.IsURL(seg.Text) {
				nl.Text = urltext.Display(seg.Text, cols)
				nl.Link = l.Link
			}
			nl.Links = spansIn(l.Links, seg.Start, seg.Start+len([]rune(seg.Text)))
			out = append(out, nl)
		}
	}
	return out
}

// segment is a piece of a line with the rune column it starts at, so the link
// spans can stay where they belong.
type segment struct {
	Text  string
	Start int
}

// segments cuts a line into text, address, text: a space-delimited token that is
// one address stands alone, and the text around it keeps its spaces.
func segments(line string) []segment {
	runes := []rune(line)
	var out []segment
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		txt := strings.TrimRight(string(runes[start:end]), " \t\n")
		if txt != "" {
			out = append(out, segment{Text: txt, Start: start})
		}
		start = -1
	}
	for i := 0; i < len(runes); {
		if runes[i] == ' ' || runes[i] == '\t' || runes[i] == '\n' {
			i++
			continue
		}
		j := i
		for j < len(runes) && runes[j] != ' ' && runes[j] != '\t' && runes[j] != '\n' {
			j++
		}
		tok := string(runes[i:j])
		if urltext.IsURL(tok) {
			flush(i)
			out = append(out, segment{Text: tok, Start: i})
		} else if start < 0 {
			start = i
		}
		i = j
	}
	flush(len(runes))
	return out
}

// spansIn keeps the link spans inside [from,to) and moves them to where the
// segment begins.
func spansIn(spans []LinkSpan, from, to int) []LinkSpan {
	if len(spans) == 0 {
		return nil
	}
	var out []LinkSpan
	for _, sp := range spans {
		a, b := sp.Start, sp.End
		if b <= from || a >= to {
			continue
		}
		if a < from {
			a = from
		}
		if b > to {
			b = to
		}
		if b > a {
			out = append(out, LinkSpan{Start: a - from, End: b - from, Href: sp.Href})
		}
	}
	return out
}

// paragraphs are the blocks that get a blank line around them. A list item, a
// table cell or a link is a row, not a paragraph: a blank line there would
// scatter the list.
var paragraphs = map[string]bool{
	"P": true, "PRE": true, "BLOCKQUOTE": true, "FIGCAPTION": true,
	"H1": true, "H2": true, "H3": true, "H4": true, "H5": true, "H6": true,
	"CAPTION": true, "DD": true, "DT": true,
}

// inline are the blocks that sit in a row rather than as paragraphs: a nav of
// links, a table cell, a button. A list item is not one of them: a list after a
// paragraph wants its gap. A blank line between them would scatter them, so
// they only get one towards a real paragraph.
var inline = map[string]bool{
	"A": true, "BUTTON": true, "TD": true, "TH": true, "SUMMARY": true,
}

// blankBefore says whether a blank line belongs between two blocks: a paragraph
// or heading always starts a new block, and everything that is not inline
// follows one with a gap.
func blankBefore(prev, cur string) bool {
	if prev == "" || cur == "" {
		return false
	}
	if paragraphs[cur] {
		return true
	}
	return paragraphs[prev] && !inline[cur]
}

// shiftSpans cuts the spans down to one piece and moves them to its start.
func shiftSpans(spans []LinkSpan, start, width int) []LinkSpan {
	if len(spans) == 0 {
		return nil
	}
	end := start + width
	var out []LinkSpan
	for _, sp := range spans {
		a, b := sp.Start, sp.End
		if b <= start || a >= end {
			continue
		}
		if a < start {
			a = start
		}
		if b > end {
			b = end
		}
		if b > a {
			out = append(out, LinkSpan{Start: a - start, End: b - start, Href: sp.Href})
		}
	}
	return out
}

// wrapText breaks one paragraph at spaces, greedily, counting columns.
func wrapText(text string, cols int) []string {
	pieces := splitText(text, cols)
	out := make([]string, 0, len(pieces))
	for _, p := range pieces {
		out = append(out, p.Text)
	}
	return out
}

// splitText is wrapText with the offsets kept: where each piece begins in the
// paragraph.
func splitText(text string, cols int) []piece {
	runes := []rune(text)
	// Trim by runes, and remember how much was cut in front.
	lead := 0
	for lead < len(runes) && (runes[lead] == ' ' || runes[lead] == '\t' || runes[lead] == '\n') {
		lead++
	}
	tail := len(runes)
	for tail > lead && (runes[tail-1] == ' ' || runes[tail-1] == '\t' || runes[tail-1] == '\n') {
		tail--
	}
	if lead >= tail {
		return nil
	}
	runes = runes[lead:tail]
	base := lead
	if cols < 1 {
		cols = 1
	}
	var out []piece
	i := 0
	for i < len(runes) {

		// The window is cols columns, not cols runes: a CJK rune takes two, a
		// combining mark none (suntoad-7xu).
		end, w := i, 0
		for end < len(runes) {
			rw := width.RuneWidth(runes[end])
			if w+rw > cols && end > i {
				break
			}
			w += rw
			end++
		}
		if end >= len(runes) {
			out = append(out, piece{Text: string(runes[i:]), Start: base + i})
			break
		}
		// Look back for the last space in the window.
		cut := -1
		for k := end; k > i; k-- {
			if isSpace(runes[k]) || isSpace(runes[k-1]) {
				cut = k
				break
			}
		}
		if cut <= i {
			// No space in the window. A Latin word is still not cut: a word torn
			// in two is no word any more when a screenreader reads it, and a line
			// that runs past the width is still one word (suntoad-m0n). A wide
			// rune is a different case - Japanese has no spaces, so a line break
			// between two CJK runes is no torn word but the ordinary break, and
			// without it the whole paragraph would run off the side
			// (suntoad-7xu). Between two emoji the same holds.
			if wideInWindow(runes, i, end) {
				out = append(out, piece{Text: strings.TrimRight(string(runes[i:end]), " \t\n"), Start: base + i})
				i = end
				for i < len(runes) && isSpace(runes[i]) {
					i++
				}
				continue
			}
			wordEnd := i
			for wordEnd < len(runes) && !isSpace(runes[wordEnd]) {
				wordEnd++
			}
			out = append(out, piece{Text: string(runes[i:wordEnd]), Start: base + i})
			i = wordEnd
			for i < len(runes) && isSpace(runes[i]) {
				i++
			}
			continue
		}
		out = append(out, piece{Text: strings.TrimRight(string(runes[i:cut]), " \t\n"), Start: base + i})
		i = cut
		for i < len(runes) && isSpace(runes[i]) {
			i++
		}
	}
	return out
}

// wideInWindow reports whether a wide rune (CJK, emoji) sits in [from,to). Only
// then is the block laid out in wide glyphs, and only then may a line break fall
// inside what would otherwise be one word: Japanese has no spaces, so without
// this the whole paragraph went out as one line - and a paragraph with a number
// in it ("1,488兆3,425億円") had a narrow pair right at the edge, which is why
// looking at the two runes beside the break was not enough (suntoad-7xu).
func wideInWindow(runes []rune, from, to int) bool {
	for i := from; i < to && i < len(runes); i++ {
		if width.RuneWidth(runes[i]) > 1 {
			return true
		}
	}
	return false
}

// isSpace says whether a rune may be broken at.
func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' }

// hasSpaceBefore reports whether a space sits in [from,to).
func hasSpaceBefore(runes []rune, from, to int) bool {
	for i := from; i < to && i < len(runes); i++ {
		if isSpace(runes[i]) {
			return true
		}
	}
	return false
}

// domScript walks the document and returns one entry per text block: headings
// with their level, list items, paragraphs, links, table cells. Each block also
// names the links inside it, in document order.
//
// Why not the accessibility tree, which would be the semantic source? Measured
// on 2026-11-27: Obscura reports an <h1> as role "generic" and has no line boxes
// at all, so heading levels and lines would be missing; Chrome reports both. The
// DOM has the structure in every browser, so it is the source, and the
// accessibility tree stays as the fallback for a page whose DOM gives nothing.
const domScript = `(() => {
  const out = [];
  // A Ref must survive a new read: the numbering lives on the window, and an
  // element that already carries a stamp keeps it. So a Ref taken before a
  // relayout still points at the same field or button afterwards; only an element
  // that left the page loses its Ref, and clicking it says so.
  let seq = window.__stRefSeq = window.__stRefSeq || 0;
  function stableRef(el) {
    const had = el.getAttribute('data-st-ref');
    if (had) {
      const n = parseInt(had, 10);
      if (n > 0) return n;
    }
    const n = ++seq;
    el.setAttribute('data-st-ref', String(n));
    window.__stRefSeq = seq;
    return n;
  }
  const blocks = new Set(['H1','H2','H3','H4','H5','H6','P','LI','A','BLOCKQUOTE','PRE','TD','TH','DT','DD','BUTTON','FIGCAPTION','SUMMARY','CAPTION']);
  const skip = new Set(['SCRIPT','STYLE','NOSCRIPT','TEMPLATE','SVG']);
  // visibleText is the text of a block without what is not text: textContent of
  // a <div> with a <style> in it is the style sheet, and a page that inlines CSS
  // read as 900 lines of page text (measured 2026-12-01 on ja.wikipedia.org:
  // 5306 lines, 185 of them CSS, against 3517 in the engine path, suntoad-7xu).
  function visibleText(el) {
    let out = '';
    for (const n of el.childNodes) {
      if (n.nodeType === 3) { out += n.nodeValue; continue; }
      if (n.nodeType !== 1) continue;
      if (skip.has(n.tagName)) continue;
      out += ' ' + visibleText(n);
    }
    return out;
  }
  function links(el) {
    const found = [];
    for (const a of el.querySelectorAll('a[href]')) {
      const t = (a.textContent || '').replace(/\s+/g, ' ').trim();
      if (t) found.push({text: t, href: a.href});
    }
    return found;
  }
  // fieldEntry turns one form control into an entry of the list.
  function fieldEntry(el) {
    const type = (el.getAttribute('type') || '').toLowerCase();
    if (type === 'hidden' || type === 'submit' || type === 'button' || type === 'reset' || type === 'image') return null;
    const ref = stableRef(el);
    let kind = 'text';
    // Obscura does not report the multiple property at all (measured
    // 2026-12-01: s.multiple was absent, s.hasAttribute('multiple') true), so the
    // attribute decides.
    const isMulti = el.tagName === 'SELECT' && el.hasAttribute('multiple');
    if (el.tagName === 'SELECT') kind = isMulti ? 'multiselect' : 'select';
    else if (el.tagName === 'TEXTAREA') kind = 'text';
    else if (type === 'checkbox' || type === 'radio' || type === 'password') kind = type;
    else if (type) kind = type;
    const labelEl = (el.labels && el.labels.length) ? el.labels[0] : null;
    let label = el.getAttribute('aria-label') || el.getAttribute('placeholder') || (labelEl ? visibleText(labelEl) : '') || el.getAttribute('title') || '';
    label = (label || '').replace(/\s+/g, ' ').trim();
    let value = el.value || '';
    if (el.tagName === 'SELECT') {
      // Obscura reports no selectedOptions and a frozen selectedIndex (measured
      // 2026-11-27: after setting index 1, the value was "en" but the index still
      // read 0), so the chosen option is found by its value.
      let chosen = null;
      for (const o of el.options) { if (o.value === el.value) { chosen = o; break; } }
      if (!chosen && el.selectedOptions && el.selectedOptions.length) chosen = el.selectedOptions[0];
      if (!chosen && el.options && el.selectedIndex >= 0) chosen = el.options[el.selectedIndex];
      if (chosen) value = chosen.text;
    }
    let options = [];
    if (el.tagName === 'SELECT') {
      // A multi select shows every option with its state: "x" for chosen, so a
      // reader hears which ones the form will send (suntoad-p39).
      for (const o of el.options) options.push(isMulti ? ((o.selected ? 'x ' : '  ') + o.text) : o.text);
      if (isMulti) {
        const chosen = [];
        for (const o of el.options) { if (o.selected) chosen.push(o.text); }
        value = chosen.join(', ');
      }
    }
    if (el.tagName === 'INPUT' && type === 'file') {
      // A file input carries a path on this machine, not a value of the page.
      const files = [];
      for (const f of (el.files || [])) files.push(f.name);
      value = files.join(', ');
    }
    return {text: '', level: 0, href: '', list: false, tag: el.tagName, ref: ref, click: false, links: [],
            field: {kind: kind, label: label, name: el.getAttribute('name') || '', value: value, checked: !!el.checked, options: options}};
  }
  let rowCounter = 0;
  function walk(el, inList, href, row) {
    const tag = el.tagName;
    if (!tag || skip.has(tag)) return;
    // A form control is where it stands: it goes into the list at this point,
    // not behind the whole page, so the reading order is the document's.
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') {
      const entry = fieldEntry(el);
      if (entry) out.push(entry);
      return;
    }
    const list = inList || tag === 'UL' || tag === 'OL';
    // A table row numbers itself: the cells of two rows must not be merged into
    // one line (suntoad-6ao.7).
    const r = tag === 'TR' ? ++rowCounter : row;
    const link = (tag === 'A' && el.getAttribute('href')) ? el.href : href;
    if (blocks.has(tag)) {
      const t = visibleText(el).replace(/\s+/g, ' ').trim();
      if (t) {
        const ref = stableRef(el);
        out.push({text: t, level: /^H[1-6]$/.test(tag) ? +tag[1] : 0, href: link || '', list: list, tag: tag, links: links(el), ref: ref, row: r, click: (tag === 'BUTTON' || tag === 'SUMMARY' || tag === 'A' || tag === 'LABEL')});
      }
      return;
    }
    for (const c of el.children) walk(c, list, link, r);
  }
  if (document.body) walk(document.body, false, '');
  return out;
})()`

// domLine is one entry of domScript's answer.
type domLine struct {
	Text  string    `json:"text"`
	Level int       `json:"level"`
	Href  string    `json:"href"`
	List  bool      `json:"list"`
	Tag   string    `json:"tag"`
	Row   int       `json:"row"`
	Ref   int       `json:"ref"`
	Click bool      `json:"click"`
	Links []domLink `json:"links"`
	Field *domField `json:"field"`
}

// domField is one form control as the browser describes it.
type domField struct {
	Kind    string   `json:"kind"`
	Label   string   `json:"label"`
	Name    string   `json:"name"`
	Value   string   `json:"value"`
	Checked bool     `json:"checked"`
	Options []string `json:"options"`
}

// domLink is one link inside a block, as the browser describes it.
type domLink struct {
	Text string `json:"text"`
	Href string `json:"href"`
}

// setTablesUpright sets a table whose row does not fit the window upright: one
// line per field, each with its column's name in front, rows separated by a blank
// line (Martin, 2026-11-28, suntoad-045).
//
// A row that fits stays a row of "a | b | c": the grid is the shorter form when
// there is room, and the CDP way knows no cell spans, so the names always fit the
// columns here.
func setTablesUpright(lines []Line, cols int) []Line {
	out := make([]Line, 0, len(lines))
	var names []string
	for i := 0; i < len(lines); {
		if lines[i].Tag != "TR" && lines[i].Tag != "TH" {
			out = append(out, lines[i])
			i++
			continue
		}
		start := i
		for i < len(lines) && (lines[i].Tag == "TR" || lines[i].Tag == "TH") {
			i++
		}
		group := lines[start:i]
		header := []Line(nil)
		if group[0].Tag == "TH" {
			names = strings.Split(group[0].Text, " | ")
			header = group[:1]
			group = group[1:]
		}
		if len(group) == 0 {
			out = append(out, lines[start:i]...)
			continue
		}
		widest := 0
		for _, row := range group {
			if n := len([]rune(row.Text)); n > widest {
				widest = n
			}
		}
		if widest <= cols {
			// It fits: the header row is read as a row, like the others.
			out = append(out, header...)
			out = append(out, group...)
			continue
		}
		for _, row := range group {
			fields := strings.Split(row.Text, " | ")
			for c, field := range fields {
				name := fmt.Sprintf("Feld %d", c+1)
				if c < len(names) && strings.TrimSpace(names[c]) != "" {
					name = strings.TrimSpace(names[c])
				}
				f := row
				f.Text = name + ": " + field
				// The first field of a row opens a block, so a blank line separates
				// the rows; the others follow it without a gap.
				f.Tag = "TD"
				if c == 0 {
					f.Tag = "P"
				}
				out = append(out, f)
			}
		}
	}
	return out
}

// linesFromDOM turns domScript's answer into lines.
func linesFromDOM(raw json.RawMessage) []Line {
	var entries []domLine
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil
	}
	out := make([]Line, 0, len(entries))
	for _, e := range entries {
		text := strings.TrimSpace(e.Text)
		if text == "" && e.Field == nil {
			continue
		}
		if e.Field != nil {
			text = ""
		}
		line := Line{Text: text, Level: e.Level, Link: e.Href, List: e.List, Ref: e.Ref, Click: e.Click, Tag: e.Tag, Row: e.Row}
		if e.Field != nil {
			line.Field = &Field{
				Kind:    FieldKind(e.Field.Kind),
				Label:   e.Field.Label,
				Value:   e.Field.Value,
				Name:    e.Field.Name,
				Checked: e.Field.Checked,
				Options: e.Field.Options,
			}
			if line.Field.Kind == "" {
				line.Field.Kind = FieldOther
			}
			if line.Field.Label == "" {
				line.Field.Label = line.Field.Name
			}
			if text == "" {
				text = fieldText(line.Field)
			}
		}
		line.Text = text
		line.Links = linkSpans(text, e.Links)
		if line.Link == "" && len(line.Links) > 0 {
			line.Link = line.Links[0].Href
		}
		out = append(out, line)
	}
	return mergeCells(out)
}

// allHeader says whether every cell of a row is a header cell.
func allHeader(cells []Line) bool {
	for _, c := range cells {
		if c.Tag != "TH" {
			return false
		}
	}
	return len(cells) > 0
}

// isCell says whether a block is a table cell.
func isCell(tag string) bool { return tag == "TD" || tag == "TH" }

// mergeCells puts the cells of one table row on one line, separated by " | ".
//
// Why: the DOM walk gives every cell its own entry, so a table read as a column
// of loose words - "Name", "Wert", "Alpha", "1" - and the reader cannot tell
// which belongs to which row (suntoad-6ao.7). A row is a line: the columns stay
// together, and each cell's links move to their place in the joined text.
func mergeCells(lines []Line) []Line {
	out := make([]Line, 0, len(lines))
	for i := 0; i < len(lines); {
		if !isCell(lines[i].Tag) {
			out = append(out, lines[i])
			i++
			continue
		}
		start := i
		rowNum := lines[i].Row
		for i < len(lines) && isCell(lines[i].Tag) && lines[i].Row == rowNum {
			i++
		}
		row := lines[start:i]
		if len(row) == 1 {
			out = append(out, row[0])
			continue
		}
		merged := row[0]
		// A row of header cells keeps its mark: the upright form needs the names.
		merged.Tag = "TR"
		if allHeader(row) {
			merged.Tag = "TH"
		}
		merged.Links = append([]LinkSpan(nil), row[0].Links...)
		merged.Click = false
		for _, cell := range row[1:] {
			// " | " between the cells, three runes.
			offset := len([]rune(merged.Text)) + 3
			merged.Text += " | " + cell.Text
			for _, s := range cell.Links {
				merged.Links = append(merged.Links, LinkSpan{
					Start: s.Start + offset,
					End:   s.End + offset,
					Href:  s.Href,
				})
			}
			merged.Click = merged.Click || cell.Click
		}
		if merged.Link == "" && len(merged.Links) > 0 {
			merged.Link = merged.Links[0].Href
		}
		out = append(out, merged)
	}
	return out
}

// linkSpans places each link in the block text. The browser reports the text a
// link shows, not its offset: offsets in JavaScript count UTF-16 units and would
// not match runes here. Searching in document order also settles the case of one
// link text appearing twice.
func linkSpans(text string, links []domLink) []LinkSpan {
	if len(links) == 0 {
		return nil
	}
	runes := []rune(text)
	from := 0
	var out []LinkSpan
	for _, l := range links {
		needle := []rune(strings.TrimSpace(l.Text))
		if len(needle) == 0 || l.Href == "" {
			continue
		}
		at := indexRunes(runes, needle, from)
		if at < 0 {
			at = indexRunes(runes, needle, 0)
		}
		if at < 0 {
			continue
		}
		out = append(out, LinkSpan{Start: at, End: at + len(needle), Href: l.Href})
		from = at + len(needle)
	}
	return out
}

// indexRunes finds needle in hay from position from on.
func indexRunes(hay, needle []rune, from int) int {
	if from < 0 || from > len(hay) {
		return -1
	}
	for i := from; i+len(needle) <= len(hay); i++ {
		match := true
		for j := range needle {
			if hay[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// settleScript waits until the document stops changing: readyState complete,
// then no DOM mutation for 200 ms, with a hard ceiling so a page that never
// calms down still gets read.
const settleScript = `new Promise((resolve) => {
  const t0 = Date.now();
  const FLOOR = 900, QUIET = 300, CEILING = 2500;
  let quiet = setTimeout(finish, QUIET);
  const ceiling = setTimeout(() => done('ceiling'), CEILING);
  let obs;
  function finish() {
    const left = FLOOR - (Date.now() - t0);
    if (left > 0) { quiet = setTimeout(finish, left); return; }
    done();
  }
  function done() {
    try { if (obs) obs.disconnect(); } catch (e) {}
    clearTimeout(ceiling);
    resolve(true);
  }
  function start() {
    obs = new MutationObserver(() => { clearTimeout(quiet); quiet = setTimeout(finish, QUIET); });
    obs.observe(document.documentElement, {subtree: true, childList: true, attributes: true, characterData: true});
  }
  if (document.readyState === 'complete') start();
  else window.addEventListener('load', start, {once: true});
})`

// whether it changed, small enough to send on every read.

// fieldText is how a form control reads on screen: what it is, what it says it
// is for, and what stands in it now. A password never shows its value - the
// screen is a public place, a shoulder is not far.
// chosenCount counts the options a multi select has marked with the leading "x "
// that fieldEntry puts in front of a chosen option.
func chosenCount(options []string) int {
	n := 0
	for _, o := range options {
		if strings.HasPrefix(o, "x ") {
			n++
		}
	}
	return n
}

func fieldText(f *Field) string {
	switch f.Kind {
	case FieldCheck, FieldRadio:
		mark := " "
		if f.Checked {
			mark = "x"
		}
		kind := "Kästchen"
		if f.Kind == FieldRadio {
			kind = "Auswahlknopf"
		}
		return fmt.Sprintf("[%s] %s: %s", mark, kind, f.Label)
	case FieldMulti:
		if len(f.Options) > 1 {
			return fmt.Sprintf("Mehrfachauswahl: %s: %s (%d von %d)", f.Label, f.Value, chosenCount(f.Options), len(f.Options))
		}
		return fmt.Sprintf("Mehrfachauswahl: %s: %s", f.Label, f.Value)
	case FieldSelect:
		if len(f.Options) > 1 {
			return fmt.Sprintf("Auswahlliste: %s: %s (%d von %d)", f.Label, f.Value, selectedIndex(f.Options, f.Value)+1, len(f.Options))
		}
		return fmt.Sprintf("Auswahlliste: %s: %s", f.Label, f.Value)
	case FieldFile:
		if f.Value == "" {
			return fmt.Sprintf("Datei: %s: (keine gewählt)", f.Label)
		}
		return fmt.Sprintf("Datei: %s: %s", f.Label, f.Value)
	case FieldPassword:
		if f.Value == "" {
			return fmt.Sprintf("Passwort: %s", f.Label)
		}
		return fmt.Sprintf("Passwort: %s: %s", f.Label, strings.Repeat("*", 6))
	default:
		if f.Value == "" {
			return fmt.Sprintf("Eingabe: %s", f.Label)
		}
		return fmt.Sprintf("Eingabe: %s: %s", f.Label, f.Value)
	}
}

// selectedIndex finds what is chosen in a select list, 0 when nothing matches.
func selectedIndex(options []string, value string) int {
	for i, o := range options {
		if o == value {
			return i
		}
	}
	return 0
}
