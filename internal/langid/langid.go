// Package langid guesses the language of a text.
//
// Prototype for suntoad-2l0: the language ladder (lang attribute, meta,
// Content-Language, --lang) already covers pages that name their language; this
// is for the ones that say nothing. The point of the prototype is to MEASURE,
// not to be installed - a wrong guess is worse than no guess, because the
// document then claims something that is not true (PDF/UA needs a language).
//
// No dependency, no model, no training data: a handful of frequent words per
// language (function words, which every language has and no other language
// uses the same way) plus a few letters that mark a language. The same text
// gives the same answer, always.
package langid

import (
	"sort"
	"strings"
	"unicode"
)

// Lang is a language tag as it would be written into a document.
type Lang string

// Guess is what the guesser thinks, and how sure it is.
type Guess struct {
	Lang Lang
	// Score is the share of the text's words that belong to this language's
	// frequent words, between 0 and 1.
	Score float64
	// Margin is the distance to the second best language. A guess with a thin
	// margin is a guess between two languages, and should not be claimed.
	Margin float64
	// Second names the runner-up, for the record.
	Second Lang
}

// sure is the margin and score a guess needs before it may be called a
// language rather than a suspicion. The numbers come from the measurement in
// docs/messungen.md. At a margin of 0.10 a document of ours was called English
// with a sure face (AGENTS.md, 0.109: its prose is German, its code blocks are
// not), so the bar sits above that.
const (
	sureMargin = 0.15
	sureScore  = 0.20
)

// Sure reports whether the guess is strong enough to be written into a
// document. Anything below stays a warning.
func (g Guess) Sure() bool { return g.Score >= sureScore && g.Margin >= sureMargin }

// words are the function words per language. Small on purpose: a long list is
// a table to maintain, and the frequent words of a language are few.
var words = map[Lang][]string{
	"de": {"der", "die", "das", "und", "ist", "nicht", "mit", "sich", "auf", "ein", "eine", "zu", "den", "dem", "des", "auch", "es", "im", "wird", "werden", "sind", "oder", "aber", "wie", "wir", "ich", "du", "man", "noch", "nur", "aus", "bei", "nach", "ueber", "unter", "kann", "muss", "wenn", "dass"},
	"en": {"the", "and", "is", "not", "with", "of", "to", "a", "in", "that", "it", "for", "on", "as", "are", "was", "were", "be", "this", "from", "or", "but", "by", "at", "which", "have", "has", "you", "we", "they", "can", "will", "would", "do", "does", "if", "there"},
	"fr": {"le", "la", "les", "et", "est", "pas", "avec", "de", "des", "du", "un", "une", "en", "que", "qui", "pour", "dans", "sur", "au", "aux", "ce", "cette", "il", "elle", "nous", "vous", "ils", "sont", "avoir", "etre", "plus", "ou", "mais", "comme", "ne"},
	"es": {"el", "la", "los", "las", "y", "es", "no", "con", "de", "del", "un", "una", "en", "que", "por", "para", "se", "su", "al", "como", "pero", "mas", "este", "esta", "son", "hay", "ser", "estar", "muy", "tambien", "cuando", "donde"},
	"it": {"il", "la", "lo", "gli", "le", "e", "non", "con", "di", "del", "un", "una", "in", "che", "per", "su", "al", "come", "ma", "questo", "questa", "sono", "ha", "hanno", "essere", "piu", "anche", "quando", "dove", "si"},
}

// marks are letters that one language writes and its neighbours do not. They
// are a hint, not a proof: one letter weighs little, several weigh more.
var marks = map[Lang]string{
	"de": "äöüß",
	"fr": "àâçéèêëîïôûùüÿœ",
	"es": "ñ¿¡áíóú",
	"it": "àèéìòù",
}

// Detect guesses the language of a text. An empty or wordless text gives an
// empty language: nothing to guess from is not a language.
func Detect(text string) Guess {
	tokens := tokenize(text)
	if len(tokens) == 0 {
		return Guess{}
	}
	scores := map[Lang]float64{}
	for lang, list := range words {
		set := make(map[string]bool, len(list))
		for _, w := range list {
			set[w] = true
		}
		hits := 0
		for _, t := range tokens {
			if set[t] {
				hits++
			}
		}
		scores[lang] = float64(hits) / float64(len(tokens))
	}
	// The letters of the language add a little: a text with umlauts is German
	// far more often than not, even if its words are few.
	lower := strings.ToLower(text)
	for lang, set := range marks {
		for _, r := range set {
			if strings.ContainsRune(lower, r) {
				scores[lang] += 0.02
			}
		}
	}
	order := make([]Lang, 0, len(scores))
	for lang := range scores {
		order = append(order, lang)
	}
	sort.Slice(order, func(i, j int) bool {
		if scores[order[i]] != scores[order[j]] {
			return scores[order[i]] > scores[order[j]]
		}
		return order[i] < order[j]
	})
	best := order[0]
	if scores[best] == 0 {
		return Guess{}
	}
	g := Guess{Lang: best, Score: scores[best]}
	if len(order) > 1 {
		g.Second = order[1]
		g.Margin = scores[best] - scores[order[1]]
	}
	return g
}

// tokenize cuts words out of the text: letters only, lowercased. Numbers,
// punctuation and markup carry no language.
func tokenize(text string) []string {
	var out []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			out = append(out, word.String())
			word.Reset()
		}
	}
	for _, r := range text {
		if unicode.IsLetter(r) {
			word.WriteRune(unicode.ToLower(r))
			continue
		}
		flush()
	}
	flush()
	return out
}
