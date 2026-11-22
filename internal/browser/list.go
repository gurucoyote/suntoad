package browser

import "suntoad/nav"

// ListItem is one row of a page the browser builds itself, such as the
// history: the text to show, and where Enter on that row leads.
type ListItem struct {
	Text string
	Href string
}

// ListPage builds a page out of rows the browser made itself. Every row is a
// link to its Href, so Enter on it loads that address and B returns to the
// list - the same keys as on any other page, no second kind of view.
func ListPage(title string, items []ListItem) *Page {
	lines := make([]Line, 0, len(items))
	for _, it := range items {
		l := Line{Text: it.Text, Field: -1}
		if it.Href != "" {
			l.Links = []LinkRef{{Col: 0, Text: it.Text, Href: it.Href}}
		}
		lines = append(lines, l)
	}
	return &Page{
		Title:  title,
		Lines:  lines,
		Nav:    nav.Build(navLines(lines, nil)),
		Fields: nil,
		Built:  true,
	}
}
