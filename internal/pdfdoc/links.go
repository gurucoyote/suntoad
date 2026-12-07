package pdfdoc

import (
	"github.com/go-pdfkit/pdfkit"
	"github.com/go-webengine/engine/pdfcanvas"

	"github.com/gurucoyote/suntoad/textlayer"
)

// pageTarget is one painted page: what an annotation is added to, and the band
// of the document it shows.
type pageTarget struct {
	page   *pdfkit.Page
	canvas *pdfcanvas.Canvas
	top    float64
	bottom float64
}

// addLinkAnnotations puts a clickable rectangle over every link, on every page
// its rectangle touches: a link that runs over a page break needs one per
// page. The rectangle is clipped to the page, converted from the layout's
// device pixels to PDF points (the y axis is flipped: PDF counts from the
// bottom), and tied to the Link structure element, so the annotation is a kid
// of the element a reader hears.
//
// PDF/UA asks a link annotation for an alternate description, so the link's
// text goes in /Contents; a link whose text is empty (an image link) falls back
// to its address.
func addLinkAnnotations(pages []pageTarget, links []textlayer.Link, pageH, scale float64) int {
	added := 0
	for _, pg := range pages {
		for _, l := range links {
			y0, y1 := l.Rect[1], l.Rect[3]
			if y1 <= pg.top || y0 >= pg.bottom {
				continue
			}
			if y0 < pg.top {
				y0 = pg.top
			}
			if y1 > pg.bottom {
				y1 = pg.bottom
			}
			x0, x1 := l.Rect[0], l.Rect[2]
			rect := pdfkit.Rect{
				X:      x0 * scale,
				Y:      pageH - (y1-pg.top)*scale,
				Width:  (x1 - x0) * scale,
				Height: (y1 - y0) * scale,
			}
			contents := l.Text
			if contents == "" {
				contents = l.Href
			}
			if pg.canvas != nil {
				if elem := pg.canvas.Element(l.Node); elem != nil {
					pg.page.AddTaggedLink(elem, rect, l.Href, contents)
					added++
					continue
				}
			}
			pg.page.AddLink(rect, l.Href)
			added++
		}
	}
	return added
}
