package browser

// The article view: the page cut down to its text.
//
// Why: a reader walks through menus, cookie bars and footers before the article,
// and on a news page that is most of the page. The extraction (internal/readable)
// picks the block that carries the article; this file makes it a view like the
// others, so navigation, search and the jump keys work as they do everywhere
// (Martin, 2026-11-27: "nun brauchen wir noch etwas readability code").
//
// The safety net lives in readable: an extraction that keeps too little of the
// page is refused, and the view then reports that instead of showing three
// lines. A refused page stays in the reading view - the reader loses nothing.

import (
	"context"
	"fmt"
	"net/url"

	"github.com/gurucoyote/suntoad/fetch"
	"github.com/gurucoyote/suntoad/internal/mathml"
	"github.com/gurucoyote/suntoad/internal/readable"
)

// Readable switches the page to the article view: only the extracted article is
// laid out. Switching back to DisplayRead lays out the whole page again, because
// Relayout uses the page's own HTML unless this view is asked for.
func (p *Page) Readable(ctx context.Context, s *fetch.Session, cols int) error {
	base, err := url.Parse(p.baseURL)
	if err != nil {
		return fmt.Errorf("article view: %w", err)
	}
	// The formula goes to LaTeX before the extraction, as in lait: an
	// extraction drops MathML as unknown markup, and afterwards it is gone.
	source, err := mathml.RewriteHTML(p.html)
	if err != nil {
		source = p.html
	}
	doc, err := readable.Extract(source, base)
	if err != nil {
		return fmt.Errorf("article view: %w", err)
	}
	p.article = doc.HTML
	p.display = DisplayArticle
	if err := p.Relayout(ctx, s, cols); err != nil {
		p.display = DisplayRead
		return err
	}
	return nil
}
