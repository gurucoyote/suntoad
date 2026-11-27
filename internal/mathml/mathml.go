// Package mathml turns MathML into LaTeX inside a page's HTML.
//
// Why: a formula in MathML is per glyph laid out; a text browser that drops the
// markup leaves a character run ("σ2=9+1+1..."), which is not a formula any more.
// LaTeX is the one text form of a formula that a reader can follow, so every
// <math> subtree is replaced by its LaTeX before the page is read (Martin,
// 2026-11-27; the gain was measured against Defuddle, /root/docs/defuddle-verstehen.md).
//
// Where it comes from: lait's webfetch (pkg/webfetch/mathml.go and rewriteMath in
// markdown.go, commit 79db922), adapted to this repository's style: exported as a
// package with one entry point, mroot keeps its index, absolut no dependency
// besides golang.org/x/net/html (which suntoad already uses).
package mathml

import (
	"strings"

	"golang.org/x/net/html"
)

// symbols maps the MathML characters that appear in practice to LaTeX.
var symbols = map[string]string{
	"α": `\alpha`, "β": `\beta`, "γ": `\gamma`, "δ": `\delta`, "ε": `\epsilon`,
	"ζ": `\zeta`, "η": `\eta`, "θ": `\theta`, "λ": `\lambda`, "μ": `\mu`,
	"ν": `\nu`, "ξ": `\xi`, "π": `\pi`, "ρ": `\rho`, "σ": `\sigma`,
	"τ": `\tau`, "φ": `\phi`, "χ": `\chi`, "ψ": `\psi`, "ω": `\omega`,
	"Γ": `\Gamma`, "Δ": `\Delta`, "Θ": `\Theta`, "Λ": `\Lambda`, "Ξ": `\Xi`,
	"Π": `\Pi`, "Σ": `\Sigma`, "Φ": `\Phi`, "Ψ": `\Psi`, "Ω": `\Omega`,
	"∞": `\infty`, "∑": `\sum`, "∏": `\prod`, "∫": `\int`, "√": `\sqrt{}`,
	"≤": `\leq`, "≥": `\geq`, "≠": `\neq`, "≈": `\approx`, "±": `\pm`,
	"×": `\times`, "÷": `\div`, "−": `-`, "·": `\cdot`, "∈": `\in`,
	"∂": `\partial`, "∇": `\nabla`, "→": `\to`, "⇒": `\Rightarrow`,
	"…": `\dots`, "°": `^\circ`, "′": `'`, "″": `''`,
}

// LaTeX renders one MathML subtree as LaTeX. The elements that appear in
// encyclopedic and scientific pages are handled; anything else falls back to its
// text, so no character is lost.
func LaTeX(n *html.Node) string {
	return strings.TrimSpace(node(n))
}

// Rewrite replaces every <math> subtree in the tree with an inline LaTeX token
// and reports how many formulas it found. The result is text, not markup, so a
// converter (Markdown) and an extraction (readability) both keep it.
func Rewrite(root *html.Node) int {
	var found []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && c.Data == "math" {
				found = append(found, c)
				continue
			}
			walk(c)
		}
	}
	walk(root)
	for _, m := range found {
		repl := " "
		if latex := LaTeX(m); latex != "" {
			repl = " $" + latex + "$ "
		}
		parent := m.Parent
		if parent == nil {
			continue
		}
		parent.InsertBefore(&html.Node{Type: html.TextNode, Data: repl}, m)
		parent.RemoveChild(m)
		// Wikipedia hides the MathML behind display:none and shows an image
		// instead; an extraction drops hidden containers, so lifting the hide on
		// the chain above the new text keeps the formula in the article.
		unhide(parent)
	}
	return len(found)
}

// RewriteHTML is Rewrite for a page as a string. A page without <math> comes back
// unchanged and unparsed, which is the common case and the cheap one.
func RewriteHTML(page string) (string, error) {
	if !strings.Contains(page, "<math") {
		return page, nil
	}
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return page, err
	}
	Rewrite(doc)
	var b strings.Builder
	if err := html.Render(&b, doc); err != nil {
		return page, err
	}
	return b.String(), nil
}

// unhide clears display:none on the chain above a rewritten formula.
func unhide(n *html.Node) {
	for depth := 0; n != nil && depth < 6; depth++ {
		if n.Type == html.ElementNode {
			kept := n.Attr[:0]
			for _, a := range n.Attr {
				if a.Key == "style" && strings.Contains(a.Val, "display") &&
					strings.Contains(strings.ReplaceAll(a.Val, " ", ""), "none") {
					continue
				}
				kept = append(kept, a)
			}
			n.Attr = kept
		}
		n = n.Parent
	}
}

func node(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	if n.Type != html.ElementNode {
		return children(n)
	}
	switch n.Data {
	case "math", "mrow", "mstyle", "mpadded", "menclose", "span", "mtable", "mtr", "mtd":
		return children(n)
	case "mi", "mn", "mtext", "ms":
		return token(n)
	case "mo":
		return operator(n)
	case "mfrac":
		return `\frac{` + childAt(n, 0) + `}{` + childAt(n, 1) + `}`
	case "msqrt":
		return `\sqrt{` + children(n) + `}`
	case "mroot":
		base, index := childAt(n, 0), childAt(n, 1)
		if index == "" {
			return `\sqrt{` + base + `}`
		}
		return `\sqrt[` + index + `]{` + base + `}`
	case "msup":
		base, sup := childAt(n, 0), childAt(n, 1)
		return `{` + base + `}^{` + sup + `}`
	case "msub":
		base, sub := childAt(n, 0), childAt(n, 1)
		return `{` + base + `}_{` + sub + `}`
	case "msubsup":
		base, sub, sup := childAt(n, 0), childAt(n, 1), childAt(n, 2)
		return `{` + base + `}_{` + sub + `}^{` + sup + `}`
	case "mover":
		base := strings.TrimSpace(childAt(n, 0))
		over := strings.TrimSpace(childAt(n, 1))
		// A line over the base is a bar, not a stacked ove symbol.
		if over == "^" || over == "¯" || over == "‾" || over == "\bar{}" {
			return `\bar{` + base + `}`
		}
		return `\overset{` + over + `}{` + base + `}`
	case "munder":
		base := strings.TrimSpace(childAt(n, 0))
		under := strings.TrimSpace(childAt(n, 1))
		return `\underset{` + under + `}{` + base + `}`
	case "annotation", "annotation-xml":
		// The TeX annotation repeats what was already built; skip it.
		return ""
	case "semantics":
		if c := n.FirstChild; c != nil {
			return node(c)
		}
		return ""
	default:
		return children(n)
	}
}

func children(n *html.Node) string {
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(node(c))
	}
	return b.String()
}

// childAt is the i-th element child, text nodes skipped: MathML puts whitespace
// between the parts of a formula and that must not count.
func childAt(n *html.Node, i int) string {
	j := 0
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			if j == i {
				return node(c)
			}
			j++
		}
	}
	return ""
}

// token renders an identifier or number: a single character stays as it is (a
// variable), a word becomes upright text, and a single Greek letter becomes its
// command.
func token(n *html.Node) string {
	text := strings.TrimSpace(content(n))
	if text == "" {
		return ""
	}
	if repl, ok := symbols[text]; ok {
		return repl
	}
	if len([]rune(text)) == 1 || isNumber(text) {
		return text
	}
	return `\text{` + text + `}`
}

// isNumber says whether a token is digits and separators only: a number in LaTeX
// is written as it stands, never as upright text.
func isNumber(s string) bool {
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r == '.' || r == ',' || r == '+' || r == '-' || r == '/' || r == '%':
		default:
			return false
		}
	}
	return s != ""
}

// operator renders an operator with the spaces a formula needs around it.
func operator(n *html.Node) string {
	text := strings.TrimSpace(content(n))
	if repl, ok := symbols[text]; ok {
		return " " + repl + " "
	}
	switch text {
	case "":
		return ""
	case ",", ";", "!", "(", ")", "[", "]":
		return text
	}
	return " " + text + " "
}

func content(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(content(c))
	}
	return b.String()
}
