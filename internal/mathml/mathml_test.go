package mathml

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

// TestFormulasBecomeLaTeX: the elements that appear in encyclopedic pages come
// out as LaTeX, not as a character run.
func TestFormulasBecomeLaTeX(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"sigma squared",
			`<math><msup><mi>σ</mi><mn>2</mn></msup></math>`,
			`{\sigma}^{2}`},
		{"fraction",
			`<math><mfrac><mn>9+1</mn><mn>8</mn></mfrac></math>`,
			`\frac{9+1}{8}`},
		{"root",
			`<math><msqrt><mn>32</mn></msqrt></math>`,
			`\sqrt{32}`},
		{"root with index",
			`<math><mroot><mn>8</mn><mn>3</mn></mroot></math>`,
			`\sqrt[3]{8}`},
		{"bar over x",
			`<math><mover><mi>x</mi><mo>¯</mo></mover></math>`,
			`\bar{x}`},
		{"sum with limits",
			`<math><munder><mo>∑</mo><mi>i</mi></munder></math>`,
			`\underset{i}{\sum}`},
		{"word as upright text",
			`<math><mi>average</mi></math>`,
			`\text{average}`},
		{"annotation is skipped",
			`<math><semantics><mi>a</mi><annotation encoding="TeX">a</annotation></semantics></math>`,
			`a`},
	}
	for _, c := range cases {
		doc, err := html.Parse(strings.NewReader("<html><body>" + c.in + "</body></html>"))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		math := findMath(doc)
		if math == nil {
			t.Fatalf("%s: no math element", c.name)
		}
		if got := LaTeX(math); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestRewriteLeavesPlainPagesAlone: a page without formulas comes back as it was,
// byte for byte.
func TestRewriteLeavesPlainPagesAlone(t *testing.T) {
	page := "<!doctype html><html><body><p>Kein Mathe.</p></body></html>"
	got, err := RewriteHTML(page)
	if err != nil {
		t.Fatal(err)
	}
	if got != page {
		t.Fatalf("the page changed:\n%s", got)
	}
}

// TestRewritePutsTheFormulaInTheText: after the rewrite the page carries the
// LaTeX as text inside $...$, and the hidden chain around it is shown.
func TestRewritePutsTheFormulaInTheText(t *testing.T) {
	page := `<html><body><p>Formel: <span style="display:none"><math>` +
		`<msup><mi>σ</mi><mn>2</mn></msup></math></span> bleibt.</p></body></html>`
	got, err := RewriteHTML(page)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `${\sigma}^{2}$`) {
		t.Fatalf("the LaTeX is not in the text:\n%s", got)
	}
	if strings.Contains(got, "display:none") {
		t.Fatalf("the formula stays hidden:\n%s", got)
	}
	if strings.Contains(got, "<math") {
		t.Fatalf("the MathML survived:\n%s", got)
	}
}

// TestRewriteCounts: what it found is what it reports.
func TestRewriteCounts(t *testing.T) {
	doc, err := html.Parse(strings.NewReader(`<html><body><math><mi>a</mi></math>` +
		`<math><mi>b</mi></math></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	if n := Rewrite(doc); n != 2 {
		t.Fatalf("Rewrite found %d formulas, want 2", n)
	}
}

func findMath(n *html.Node) *html.Node {
	if n.Type == html.ElementNode && n.Data == "math" {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if m := findMath(c); m != nil {
			return m
		}
	}
	return nil
}
