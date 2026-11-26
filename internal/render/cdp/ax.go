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
	Link  string // href of the link this line belongs to
	List  bool   // inside a list item
	Ref   int    // backend node id, for a later key on this line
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

// wrapLines breaks paragraphs into lines of at most cols runes. It is only
// needed where the browser reports no line boxes: Obscura does not (measured
// 2026-11-27: 0 InlineTextBox nodes on a Wikipedia page over 15 s, 1001
// StaticText), Chrome does. The first piece keeps the heading level, all pieces
// keep the link they belong to.
func wrapLines(lines []Line, cols int) []Line {
	if cols <= 0 {
		return lines
	}
	out := make([]Line, 0, len(lines))
	for _, l := range lines {
		parts := wrapText(l.Text, cols)
		if len(parts) == 0 {
			continue
		}
		first := l
		first.Text = parts[0]
		out = append(out, first)
		for _, p := range parts[1:] {
			out = append(out, Line{Text: p, Link: l.Link, List: l.List, Ref: l.Ref})
		}
	}
	return out
}

// wrapText breaks one paragraph at spaces, greedily, counting runes.
func wrapText(text string, cols int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var out []string
	cur := []rune{}
	for _, word := range strings.Fields(text) {
		w := []rune(word)
		if len(cur) > 0 && len(cur)+1+len(w) > cols {
			out = append(out, string(cur))
			cur = cur[:0]
		}
		for len(w) > cols {
			if len(cur) > 0 {
				out = append(out, string(cur))
				cur = cur[:0]
			}
			out = append(out, string(w[:cols]))
			w = w[cols:]
		}
		if len(cur) > 0 {
			cur = append(cur, ' ')
		}
		cur = append(cur, w...)
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}

// domScript walks the document and returns one entry per text block: headings
// with their level, list items, paragraphs, links, table cells.
//
// Why not the accessibility tree, which would be the semantic source? Measured
// on 2026-11-27: Obscura reports an <h1> as role "generic" and has no line
// boxes at all, so heading levels and lines would be missing; Chrome reports
// both. The DOM has the structure in every browser, so it is the source P0
// uses, and the accessibility tree stays as the fallback for a page whose DOM
// gives nothing.
const domScript = `(() => {
  const out = [];
  const blocks = new Set(['H1','H2','H3','H4','H5','H6','P','LI','A','BLOCKQUOTE','PRE','TD','TH','DT','DD','BUTTON','LABEL','FIGCAPTION','SUMMARY','CAPTION']);
  const skip = new Set(['SCRIPT','STYLE','NOSCRIPT','TEMPLATE','SVG']);
  function walk(el, inList, href) {
    const tag = el.tagName;
    if (!tag || skip.has(tag)) return;
    const list = inList || tag === 'UL' || tag === 'OL';
    const link = (tag === 'A' && el.getAttribute('href')) ? el.href : href;
    if (blocks.has(tag)) {
      const t = (el.textContent || '').replace(/\s+/g, ' ').trim();
      if (t) out.push({text: t, level: /^H[1-6]$/.test(tag) ? +tag[1] : 0, href: link || '', list: list, tag: tag});
      return;
    }
    for (const c of el.children) walk(c, list, link);
  }
  if (document.body) walk(document.body, false, '');
  return out;
})()`

// domLine is one entry of domScript's answer.
type domLine struct {
	Text  string `json:"text"`
	Level int    `json:"level"`
	Href  string `json:"href"`
	List  bool   `json:"list"`
	Tag   string `json:"tag"`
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
		out = append(out, Line{Text: text, Level: e.Level, Link: e.Href, List: e.List})
	}
	return out
}
