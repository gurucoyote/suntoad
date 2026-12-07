package browser

// The article view: only the article, and back to the whole page again.

import (
	"context"
	"strings"
	"testing"

	"github.com/gurucoyote/suntoad/internal/readable"
)

// TestArticleViewKeepsTheTextAndGoesBack: the article view lays out the
// extracted text, and switching back gives the whole page again - the page's own
// HTML is untouched by the view (suntoad-9se-Artikel).
func TestArticleViewKeepsTheTextAndGoesBack(t *testing.T) {
	p, sess := displayPage(t)
	whole := strings.Join(lineTexts(p.Lines), "\n")
	if err := p.SetDisplay(DisplayArticle, sess, context.Background(), 60); err != nil {
		t.Fatalf("article view: %v", err)
	}
	if p.Display() != DisplayArticle {
		t.Fatalf("display is %v", p.Display())
	}
	article := strings.Join(lineTexts(p.Lines), "\n")
	if !strings.Contains(article, "Probe") && !strings.Contains(article, "Kapitel") {
		t.Fatalf("the article view lost the text:\n%s", article)
	}
	if len(p.Lines) == 0 {
		t.Fatalf("the article view is empty")
	}
	if err := p.SetDisplay(DisplayRead, sess, context.Background(), 60); err != nil {
		t.Fatalf("back: %v", err)
	}
	if got := strings.Join(lineTexts(p.Lines), "\n"); got != whole {
		t.Fatalf("the page did not come back unchanged")
	}
}

// TestParseArticleView: the words a reader may type for the view.
func TestParseArticleView(t *testing.T) {
	for _, word := range []string{"article", "readable", "ARTICLE"} {
		d, ok := ParseDisplay(word)
		if !ok || d != DisplayArticle {
			t.Fatalf("ParseDisplay(%q) = %v, %v", word, d, ok)
		}
	}
	if got := DisplayArticle.String(); got != "article" {
		t.Fatalf("DisplayArticle.String() = %q", got)
	}
	if !strings.Contains(readable.ErrTooLittle.Error(), "too little") {
		t.Fatalf("the refusal lost its reason: %v", readable.ErrTooLittle)
	}
}
