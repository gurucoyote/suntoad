package pdfdoc

// suntoad-ni8: PDF/UA-1 rule 7.2-29 wants every /Lang to be a Language-Tag as
// RFC 3066 defines it - "de-DE", never "de_DE". A page that writes its language
// with an underscore reaches the structure tree unchanged (the engine copies
// the attribute, pdfcanvas/tags.go), and veraPDF rejects the whole document for
// that one value (measured on a real page, docs/messungen.md 2026-11-21).
//
// Like the heading order this is an option: the default export stays true to the
// page, and a caller who makes the PDF/UA claim can ask for the repair.

import (
	"strings"
)

// normalizeLangTags rewrites the values of lang and xml:lang attributes so they
// are RFC 3066 tags: an underscore becomes a hyphen and surrounding white space
// goes. A value that is not a tag even after that is left alone rather than
// guessed at - a wrong language is worse than a refused document.
func normalizeLangTags(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	lower := strings.ToLower(src)

	// scan finds the next lang attribute at or after i and answers its value
	// span within src.
	var i int
	for i < len(src) {
		j := indexLang(lower, i)
		if j < 0 {
			b.WriteString(src[i:])
			break
		}
		if !insideTag(lower, j) {
			// Text that happens to read lang="..." is text, not an attribute.
			b.WriteString(src[i : j+4])
			i = j + 4
			continue
		}
		// j is the start of "lang" or "xml:lang"; the name ends there.
		nameEnd := j + len("lang")
		if strings.HasPrefix(lower[j:], "xml:lang") {
			nameEnd = j + len("xml:lang")
		}
		b.WriteString(src[i:nameEnd])
		// Skip the spaces before =, then the opening quote.
		k := nameEnd
		for k < len(src) && (src[k] == ' ' || src[k] == '\t' || src[k] == '\n' || src[k] == '\r') {
			k++
		}
		if k >= len(src) || src[k] != '=' {
			i = nameEnd // not an attribute after all: keep going behind the name
			continue
		}
		b.WriteString(src[nameEnd : k+1])
		k++
		for k < len(src) && (src[k] == ' ' || src[k] == '\t' || src[k] == '\n' || src[k] == '\r') {
			k++
		}
		if k >= len(src) || (src[k] != '"' && src[k] != '\'') {
			i = k
			continue
		}
		quote := src[k]
		b.WriteByte(quote)
		k++
		end := strings.IndexByte(src[k:], quote)
		if end < 0 {
			b.WriteString(src[k:])
			i = len(src)
			break
		}
		value := src[k : k+end]
		b.WriteString(langTag(value))
		b.WriteByte(quote)
		i = k + end + 1
	}
	return b.String()
}

// insideTag says whether the offset sits between a < and a >, so an attribute
// name is meant and not the same letters in running text.
func insideTag(lower string, off int) bool {
	lt := strings.LastIndexByte(lower[:off], '<')
	gt := strings.LastIndexByte(lower[:off], '>')
	return lt >= 0 && lt > gt
}

// indexLang finds the next lang attribute name in the lowered source, at or
// after i. It looks for the name where an attribute can start, so "language" and
// "data-lang" are not mistakes for it.
func indexLang(lower string, i int) int {
	for {
		j := strings.Index(lower[i:], "lang")
		if j < 0 {
			return -1
		}
		j += i
		// A preceding ":" is fine (xml:lang), a preceding "-" or a letter is
		// part of another name (data-lang, language).
		if j > 0 {
			prev := lower[j-1]
			if (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9') || prev == '-' || prev == '_' {
				i = j + 4
				continue
			}
		}
		return j
	}
}

// langTag turns an attribute value into a Language-Tag: underscores become
// hyphens, white space goes, and an empty result stays empty.
func langTag(value string) string {
	v := strings.TrimSpace(value)
	v = strings.ReplaceAll(v, "_", "-")
	if v == "" || !isLanguageTag(v) {
		// Not a tag: give back what the page had, only without the white space.
		return strings.TrimSpace(value)
	}
	return v
}

// isLanguageTag is veraPDF's own test for rule 7.2-29:
// ^[a-zA-Z]{1,8}(-[a-zA-Z0-9]{1,8})*$
func isLanguageTag(v string) bool {
	parts := strings.Split(v, "-")
	for i, p := range parts {
		if p == "" || len(p) > 8 {
			return false
		}
		for _, c := range p {
			letter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
			digit := c >= '0' && c <= '9'
			if i == 0 && !letter {
				return false
			}
			if !letter && !digit {
				return false
			}
		}
	}
	return true
}
