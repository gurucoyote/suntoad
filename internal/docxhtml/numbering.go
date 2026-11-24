package docxhtml

// Numbering and lists. A list in a docx is three things that must agree:
// the paragraph points at a numId, the num points at an abstractNum, and the
// abstractNum carries the level definitions (format, text, indentation).
// Get one of them wrong and Word either repairs the file or silently drops the
// numbers.

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

var lvlOrder = []string{
	"w:start", "w:numFmt", "w:lvlRestart", "w:pStyle", "w:isLgl", "w:suff",
	"w:lvlText", "w:lvlPicBulletId", "w:legacy", "w:lvlJc", "w:pPr", "w:rPr",
}

var numOrder = []string{"w:abstractNumId", "w:lvlOverride"}

var absOrder = []string{
	"w:nsid", "w:multiLevelType", "w:tmpl", "w:name", "w:styleLink",
	"w:numStyleLink", "w:lvl",
}

type listLevel struct {
	Ilvl  int    `json:"level"`
	Fmt   string `json:"format"`
	Text  string `json:"text"`
	Start int    `json:"start"`
	Left  int    `json:"left,omitempty"`
	Hang  int    `json:"hanging,omitempty"`
}

type absNumbering struct {
	ID     int         `json:"abstractId"`
	Name   string      `json:"name,omitempty"`
	Levels []listLevel `json:"levels"`
	Node   *node       `json:"-"`
}

type numDef struct {
	ID        int          `json:"numId"`
	AbsID     int          `json:"abstractId"`
	Overrides []levelStart `json:"overrides,omitempty"`
	Node      *node        `json:"-"`
}

type levelStart struct {
	Ilvl  int `json:"level"`
	Start int `json:"start"`
}

func (d *doc) numberingRoot() *node {
	for _, root := range d.number {
		if root.isElement("w:numbering") {
			return root
		}
	}
	return nil
}

// abstractNums lists the abstract definitions in document order.
func (d *doc) abstractNums() []absNumbering {
	root := d.numberingRoot()
	if root == nil {
		return nil
	}
	var out []absNumbering
	for _, a := range root.kids("w:abstractNum") {
		an := absNumbering{Node: a}
		an.ID, _ = intAttr(a, "w:abstractNumId")
		if n := a.child("w:name"); n != nil {
			an.Name, _ = n.attr("w:val")
		}
		for _, l := range a.kids("w:lvl") {
			lv := listLevel{Start: 1}
			lv.Ilvl, _ = intAttr(l, "w:ilvl")
			if f := l.child("w:numFmt"); f != nil {
				lv.Fmt, _ = f.attr("w:val")
			}
			if t := l.child("w:lvlText"); t != nil {
				lv.Text, _ = t.attr("w:val")
			}
			if s := l.child("w:start"); s != nil {
				lv.Start, _ = intAttr(s, "w:val")
			}
			if pPr := l.child("w:pPr"); pPr != nil {
				if ind := pPr.child("w:ind"); ind != nil {
					lv.Left, _ = intAttr(ind, "w:left")
					lv.Hang, _ = intAttr(ind, "w:hanging")
				}
			}
			an.Levels = append(an.Levels, lv)
		}
		out = append(out, an)
	}
	return out
}

// numDefs lists the concrete numbers (what a paragraph's numId points at).
func (d *doc) numDefs() []numDef {
	root := d.numberingRoot()
	if root == nil {
		return nil
	}
	var out []numDef
	for _, n := range root.kids("w:num") {
		nd := numDef{Node: n}
		nd.ID, _ = intAttr(n, "w:numId")
		if a := n.child("w:abstractNumId"); a != nil {
			nd.AbsID, _ = intAttr(a, "w:val")
		}
		for _, ov := range n.kids("w:lvlOverride") {
			lv, _ := intAttr(ov, "w:ilvl")
			if s := ov.child("w:startOverride"); s != nil {
				st, _ := intAttr(s, "w:val")
				nd.Overrides = append(nd.Overrides, levelStart{Ilvl: lv, Start: st})
			}
		}
		out = append(out, nd)
	}
	return out
}

func (d *doc) numByID(id int) *numDef {
	for _, n := range d.numDefs() {
		if n.ID == id {
			cp := n
			return &cp
		}
	}
	return nil
}

func (d *doc) abstractByID(id int) *absNumbering {
	for _, a := range d.abstractNums() {
		if a.ID == id {
			cp := a
			return &cp
		}
	}
	return nil
}

func intAttr(n *node, name string) (int, bool) {
	v, ok := n.attr(name)
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return 0, false
	}
	return i, true
}

// paraNumbering returns the numId and level a paragraph carries, and whether it
// has numbering at all.
func paraNumbering(p *para) (numID, ilvl int, ok bool) {
	pPr := p.Node.child("w:pPr")
	if pPr == nil {
		return 0, 0, false
	}
	np := pPr.child("w:numPr")
	if np == nil {
		return 0, 0, false
	}
	id := 0
	lvl := 0
	if n := np.child("w:numId"); n != nil {
		id, _ = intAttr(n, "w:val")
	}
	if l := np.child("w:ilvl"); l != nil {
		lvl, _ = intAttr(l, "w:val")
	}
	return id, lvl, id != 0
}

// counter tracks the running number per level for one numbering instance.
type counter struct {
	perNum map[int]map[int]int
	last   map[int]int
}

func newCounter() *counter {
	return &counter{perNum: map[int]map[int]int{}, last: map[int]int{}}
}

// step moves the counter for a paragraph and returns the numbers per level.
func (c *counter) step(numID, ilvl, start int) map[int]int {
	if c.perNum[numID] == nil {
		c.perNum[numID] = map[int]int{}
	}
	lv := c.perNum[numID]
	prev, seen := c.last[numID]
	if !seen || ilvl < prev {
		for k := range lv {
			if k > ilvl {
				delete(lv, k)
			}
		}
	}
	lv[ilvl]++
	if lv[ilvl] < start {
		lv[ilvl] = start
	}
	c.last[numID] = ilvl
	cp := map[int]int{}
	for k, v := range lv {
		cp[k] = v
	}
	return cp
}

// formatNumber renders a level's fmt/text pair with the current counters.
func formatNumber(an *absNumbering, ilvl int, counts map[int]int) string {
	if an == nil {
		return ""
	}
	var lv *listLevel
	for i := range an.Levels {
		if an.Levels[i].Ilvl == ilvl {
			lv = &an.Levels[i]
		}
	}
	if lv == nil {
		return ""
	}
	if lv.Fmt == "bullet" {
		return lv.Text
	}
	out := lv.Text
	for i := 0; i < 9; i++ {
		token := "%" + strconv.Itoa(i+1)
		if !strings.Contains(out, token) {
			continue
		}
		n := counts[i]
		if n == 0 {
			n = 1
		}
		sub := an
		var subLv *listLevel
		for j := range sub.Levels {
			if sub.Levels[j].Ilvl == i {
				subLv = &sub.Levels[j]
			}
		}
		rendered := renderCount(n, subLv)
		out = strings.ReplaceAll(out, token, rendered)
	}
	return out
}

func renderCount(n int, lv *listLevel) string {
	fmtName := "decimal"
	if lv != nil && lv.Fmt != "" {
		fmtName = lv.Fmt
	}
	switch fmtName {
	case "decimalZero":
		return fmt.Sprintf("%02d", n)
	case "lowerLetter":
		return alpha(n, 'a')
	case "upperLetter":
		return alpha(n, 'A')
	case "lowerRoman":
		return strings.ToLower(roman(n))
	case "upperRoman":
		return roman(n)
	case "bullet":
		if lv != nil {
			return lv.Text
		}
		return ""
	}
	return strconv.Itoa(n)
}

func alpha(n int, base rune) string {
	if n < 1 {
		n = 1
	}
	return string(rune(int(base) + (n-1)%26))
}

func roman(n int) string {
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var b strings.Builder
	for i, v := range vals {
		for n >= v {
			b.WriteString(syms[i])
			n -= v
		}
	}
	return b.String()
}

// labels walks the document and returns the rendered number of every numbered
// paragraph, keyed by paragraph index.
func (d *doc) labels() map[int]string {
	out := map[int]string{}
	c := newCounter()
	for _, p := range d.paragraphs() {
		numID, ilvl, ok := paraNumbering(p)
		if !ok {
			continue
		}
		nd := d.numByID(numID)
		if nd == nil {
			continue
		}
		an := d.abstractByID(nd.AbsID)
		start := 1
		if an != nil {
			for _, lv := range an.Levels {
				if lv.Ilvl == ilvl {
					start = lv.Start
				}
			}
		}
		for _, ov := range nd.Overrides {
			if ov.Ilvl == ilvl {
				start = ov.Start
			}
		}
		counts := c.step(numID, ilvl, start)
		out[p.Index] = formatNumber(an, ilvl, counts)
	}
	return out
}

// bulletChar renders the private-use characters Word stores for bullets, which
// come from the Symbol or Wingdings font and look like garbage outside Word.
func bulletChar(s string) string {
	switch s {
	case "\uf0b7", "\u2022":
		return "\u2022"
	case "\uf0a7", "\u25aa":
		return "\u25aa"
	case "\uf06e":
		return "\u25a0"
	case "\uf0d8", "\u25ca":
		return "\u25ca"
	case "\uf0fc":
		return "\u2713"
	case "":
		return "(none)"
	}
	if r := []rune(s); len(r) == 1 && r[0] >= 0xF000 && r[0] <= 0xF0FF {
		return fmt.Sprintf("(Symbol 0x%02X)", r[0]-0xF000)
	}
	return s
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// showList prints the numbering of one paragraph, with the label it renders to.
func (d *doc) showList(a address, p *para, asJSON bool) error {
	numID, ilvl, ok := paraNumbering(p)
	if !ok {
		if asJSON {
			fmt.Printf("{\"address\": %q, \"numbering\": false}\n", a.String())
			return nil
		}
		fmt.Printf("%s\thas no numbering\n", a)
		return nil
	}
	nd := d.numByID(numID)
	an := absNumbering{}
	if nd != nil {
		if x := d.abstractByID(nd.AbsID); x != nil {
			an = *x
		}
	}
	var lv *listLevel
	for i := range an.Levels {
		if an.Levels[i].Ilvl == ilvl {
			lv = &an.Levels[i]
		}
	}
	label := d.labels()[p.Index]
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{
			"address": a.String(), "numbering": true, "numId": numID,
			"abstractId": an.ID, "level": ilvl, "levelDef": lv, "label": label,
		})
	}
	name := an.Name
	if name == "" {
		name = "unnamed"
	}
	fmt.Printf("%s\tnumId %d, abstract %d (%s), level %d\n", a, numID, an.ID, name, ilvl)
	if lv != nil {
		if lv.Fmt == "bullet" {
			fmt.Printf("format\tbullet %s\n", bulletChar(lv.Text))
			fmt.Printf("renders\t%s\n", bulletChar(lv.Text))
		} else {
			fmt.Printf("format\t%s %s\n", lv.Fmt, lv.Text)
			fmt.Printf("renders\t%s\n", label)
		}
		if lv.Left != 0 || lv.Hang != 0 {
			fmt.Printf("indent\tleft %d twips, hanging %d twips\n", lv.Left, lv.Hang)
		}
	}
	return nil
}

// setNumbering writes numPr into a paragraph, in schema order.
func setNumbering(p *para, numID, ilvl int) {
	pPr := p.Node.child("w:pPr")
	if pPr == nil {
		pPr = &node{kind: kElement, raw: "<w:pPr>", name: "w:pPr", parent: p.Node}
		p.Node.children = append([]*node{pPr}, p.Node.children...)
	}
	np := pPr.child("w:numPr")
	if np == nil {
		np = putOrdered(pPr, "w:numPr", "<w:numPr>", pPrOrder)
	}
	putOrdered(np, "w:ilvl", `<w:ilvl w:val="`+strconv.Itoa(ilvl)+`"/>`, numPrOrder)
	putOrdered(np, "w:numId", `<w:numId w:val="`+strconv.Itoa(numID)+`"/>`, numPrOrder)
}

var numPrOrder = []string{"w:ilvl", "w:numId", "w:numberingChange", "w:ins"}

func removeNumbering(p *para) {
	pPr := p.Node.child("w:pPr")
	if pPr == nil {
		return
	}
	dropChild(pPr, "w:numPr")
}

// addNumInstance adds a w:num that points at the same abstract definition but
// starts fresh - the way Word restarts a list without touching the definition.
func (d *doc) addNumInstance(absID, ilvl, start int) int {
	root := d.numberingRoot()
	maxID := 0
	for _, nd := range d.numDefs() {
		if nd.ID > maxID {
			maxID = nd.ID
		}
	}
	id := maxID + 1
	n := &node{kind: kElement, raw: `<w:num w:numId="` + strconv.Itoa(id) + `">`, name: "w:num", parent: root}
	putOrdered(n, "w:abstractNumId", `<w:abstractNumId w:val="`+strconv.Itoa(absID)+`"/>`, numOrder)
	ov := &node{kind: kElement, raw: `<w:lvlOverride w:ilvl="` + strconv.Itoa(ilvl) + `">`, name: "w:lvlOverride", parent: n}
	so := &node{kind: kElement, raw: `<w:startOverride w:val="` + strconv.Itoa(start) + `"/>`, name: "w:startOverride", selfClose: true, parent: ov}
	ov.children = append(ov.children, so)
	n.children = append(n.children, ov)
	openUp(root)
	root.children = append(root.children, n)
	return id
}

// newNumbering creates an abstract definition plus a matching instance.

// level 0 is "1.", level 1 is "1.1.", and so on

// abstract definitions come before every w:num
