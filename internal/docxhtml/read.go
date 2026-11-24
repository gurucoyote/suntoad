package docxhtml

// Reading: the same document as plain text for a person and as JSON for a tool.

import (
	"fmt"
	"strconv"
	"strings"
)

type jsonRun struct {
	Text   string `json:"text"`
	Bold   bool   `json:"bold,omitempty"`
	Italic bool   `json:"italic,omitempty"`
	Under  bool   `json:"underline,omitempty"`
	Size   int    `json:"size,omitempty"`
	Color  string `json:"color,omitempty"`
	Font   string `json:"font,omitempty"`
}

type jsonPara struct {
	Index int       `json:"index"`
	Style string    `json:"style,omitempty"`
	Name  string    `json:"name,omitempty"`
	Text  string    `json:"text"`
	Runs  []jsonRun `json:"runs,omitempty"`
}

type jsonTable struct {
	Index int        `json:"index"`
	Rows  [][]string `json:"rows"`
}

type jsonSection struct {
	Index     int    `json:"index"`
	FirstPara int    `json:"firstParagraph"`
	LastPara  int    `json:"lastParagraph"`
	Summary   string `json:"summary,omitempty"`
}

type jsonBox struct {
	Index      int        `json:"index"`
	Paragraphs []jsonPara `json:"paragraphs"`
}

type jsonDoc struct {
	Path         string        `json:"path"`
	Paragraphs   []jsonPara    `json:"paragraphs"`
	Tables       []jsonTable   `json:"tables,omitempty"`
	TextBoxes    []jsonBox     `json:"textBoxes,omitempty"`
	SectionList  []jsonSection `json:"sectionList,omitempty"`
	Sections     int           `json:"sections"`
	Tracking     bool          `json:"tracking"`
	Revisions    int           `json:"revisions"`
	Words        int           `json:"words"`
	StylesInUse  []string      `json:"stylesInUse,omitempty"`
	SectionSizes []string      `json:"sectionSizes,omitempty"`
}

func (d *doc) tracking() bool {
	for _, root := range d.settings {
		if root.isElement("w:settings") && root.child("w:trackRevisions") != nil {
			return true
		}
	}
	return false
}

func (d *doc) revisionCount() int {
	n := 0
	for _, c := range d.body.children {
		walk(c, func(x *node) bool {
			if x.isElement("w:ins") || x.isElement("w:del") {
				n++
			}
			return true
		})
	}
	return n
}

func (d *doc) words() int {
	n := 0
	for _, p := range d.paragraphs() {
		n += len(strings.Fields(p.Text))
	}
	return n
}

func toJSONPara(p *para) jsonPara {
	jp := jsonPara{Index: p.Index, Style: p.Style, Name: p.Name, Text: p.Text}
	for _, r := range p.Runs {
		jp.Runs = append(jp.Runs, jsonRun{Text: r.Text, Bold: r.Bold, Italic: r.Italic,
			Under: r.Under, Size: r.Size, Color: r.Color, Font: r.Font})
	}
	return jp
}

// outlineLevel returns the heading level of a paragraph, 0 when it is no heading.
func (d *doc) outlineLevel(p *para) int {
	if p.Style != "" {
		if lvl := headingLevel(p.Name); lvl > 0 {
			return lvl
		}
		if pPr := p.Node.child("w:pPr"); pPr != nil {
			if o := pPr.child("w:outlineLvl"); o != nil {
				if v, ok := o.attr("w:val"); ok {
					if n, err := strconv.Atoi(v); err == nil && n < 9 {
						return n + 1
					}
				}
			}
		}
	}
	return 0
}

// headingLevel reads the number out of a heading style name, in English and in
// German, because Word's built-in names come translated in German documents.
func headingLevel(name string) int {
	for _, prefix := range []string{"heading", "überschrift", "uberschrift"} {
		lower := strings.ToLower(name)
		if idx := strings.Index(lower, prefix); idx >= 0 {
			rest := strings.TrimSpace(name[idx+len(prefix):])
			rest = strings.TrimPrefix(rest, " ")
			if n, err := strconv.Atoi(strings.TrimSpace(rest)); err == nil {
				return n
			}
			if strings.TrimSpace(rest) == "" {
				return 1
			}
		}
	}
	return 0
}

// printAddress prints one paragraph, one character range, one cell or one
// section, the way the other commands would describe it.

// sectionSummary describes a section: which paragraphs it holds, then page size
// and margins in centimetres, because twips mean nothing to a reader.
func sectionSummary(sec section) string {
	s := sec.Node
	var parts []string
	if sec.First <= sec.Last {
		parts = append(parts, fmt.Sprintf("paragraphs p%d-p%d", sec.First, sec.Last))
	} else {
		parts = append(parts, "no paragraphs")
	}
	if sz := s.child("w:pgSz"); sz != nil {
		w, _ := sz.attr("w:w")
		h, _ := sz.attr("w:h")
		orient, _ := sz.attr("w:orient")
		parts = append(parts, fmt.Sprintf("page %s x %s cm", twipsToCm(w), twipsToCm(h)))
		if orient != "" {
			parts = append(parts, "orient "+orient)
		}
	}
	if m := s.child("w:pgMar"); m != nil {
		top, _ := m.attr("w:top")
		bottom, _ := m.attr("w:bottom")
		left, _ := m.attr("w:left")
		right, _ := m.attr("w:right")
		parts = append(parts, fmt.Sprintf("margins top %s bottom %s left %s right %s cm",
			twipsToCm(top), twipsToCm(bottom), twipsToCm(left), twipsToCm(right)))
	}
	if t := s.child("w:type"); t != nil {
		if v, ok := t.attr("w:val"); ok {
			parts = append(parts, "start "+v)
		}
	}
	if len(parts) == 0 {
		return "empty"
	}
	return strings.Join(parts, ", ")
}

// twipsToCm converts twips (1/1440 inch) to centimetres with one decimal.
func twipsToCm(v string) string {
	n, err := strconv.Atoi(v)
	if err != nil {
		return "?"
	}
	return strconv.FormatFloat(float64(n)/1440*2.54, 'f', 1, 64)
}

func formatOf(r run) string {
	var parts []string
	if r.Bold {
		parts = append(parts, "b")
	}
	if r.Italic {
		parts = append(parts, "i")
	}
	if r.Under {
		parts = append(parts, "u")
	}
	if r.Size > 0 {
		parts = append(parts, strconv.Itoa(r.Size)+"pt")
	}
	if r.Color != "" {
		parts = append(parts, "#"+r.Color)
	}
	if r.Font != "" {
		parts = append(parts, r.Font)
	}
	if len(parts) == 0 {
		return "plain"
	}
	return strings.Join(parts, " ")
}

func oneLine(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", " / ")
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

var debugSpans bool
