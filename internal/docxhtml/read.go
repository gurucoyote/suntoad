package docxhtml

// Reading: the heading level of a paragraph, out of its style name.

import (
	"strconv"
	"strings"
)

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
