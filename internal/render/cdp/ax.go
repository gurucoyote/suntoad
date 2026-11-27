package cdp

import (
	"encoding/json"
	"fmt"
	"strings"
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
	Ref   int  // the element this line came from, valid for one read
	Click bool // the element can be clicked (button, summary, link)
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

// Text is the page as one block, the way -plain prints it.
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
	out := make([]Line, 0, len(lines))
	for _, l := range lines {
		for i, p := range splitText(l.Text, cols) {
			nl := Line{Text: p.Text, List: l.List, Ref: l.Ref, Link: l.Link, Click: l.Click}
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

// wrapText breaks one paragraph at spaces, greedily, counting runes.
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
		// A word longer than the line is cut at the edge.
		if i+cols <= len(runes) && !hasSpaceBefore(runes, i, i+cols) && i+cols < len(runes) && !isSpace(runes[i+cols]) {
			// no break opportunity inside: fall through to the space search
		}
		end := i + cols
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
			// Nothing but one long word: cut at the edge.
			out = append(out, piece{Text: string(runes[i:end]), Start: base + i})
			i = end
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
  let counter = 0;
  const blocks = new Set(['H1','H2','H3','H4','H5','H6','P','LI','A','BLOCKQUOTE','PRE','TD','TH','DT','DD','BUTTON','LABEL','FIGCAPTION','SUMMARY','CAPTION']);
  const skip = new Set(['SCRIPT','STYLE','NOSCRIPT','TEMPLATE','SVG']);
  function links(el) {
    const found = [];
    for (const a of el.querySelectorAll('a[href]')) {
      const t = (a.textContent || '').replace(/\s+/g, ' ').trim();
      if (t) found.push({text: t, href: a.href});
    }
    return found;
  }
  function walk(el, inList, href) {
    const tag = el.tagName;
    if (!tag || skip.has(tag)) return;
    const list = inList || tag === 'UL' || tag === 'OL';
    const link = (tag === 'A' && el.getAttribute('href')) ? el.href : href;
    if (blocks.has(tag)) {
      const t = (el.textContent || '').replace(/\s+/g, ' ').trim();
      if (t) {
        const ref = ++counter;
        el.setAttribute('data-st-ref', String(ref));
        out.push({text: t, level: /^H[1-6]$/.test(tag) ? +tag[1] : 0, href: link || '', list: list, tag: tag, links: links(el), ref: ref, click: (tag === 'BUTTON' || tag === 'SUMMARY' || tag === 'A' || tag === 'LABEL')});
      }
      return;
    }
    for (const c of el.children) walk(c, list, link);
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
	Ref   int       `json:"ref"`
	Click bool      `json:"click"`
	Links []domLink `json:"links"`
}

// domLink is one link inside a block, as the browser describes it.
type domLink struct {
	Text string `json:"text"`
	Href string `json:"href"`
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
		if text == "" {
			continue
		}
		line := Line{Text: text, Level: e.Level, Link: e.Href, List: e.List, Ref: e.Ref, Click: e.Click}
		line.Links = linkSpans(text, e.Links)
		if line.Link == "" && len(line.Links) > 0 {
			line.Link = line.Links[0].Href
		}
		out = append(out, line)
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
