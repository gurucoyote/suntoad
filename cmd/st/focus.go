package main

import "strings"

// setFocus hides or shows the agent's thoughts on the conversation page. The
// blocks stay in the session; the page simply leaves them out, so a reader who
// only wants what was said does not have to fold anything (Martin, 04.12.).
//
// ":focus" alone toggles. ":focus off" (or "aus") hides the thoughts,
// ":focus on" (or "an") brings every block back - Martin's words.
func (a *app) setFocus(arg string) {
	if a.ai == nil {
		a.msg = "kein Gespräch offen"
		return
	}
	hide := !a.ai.hideThinking
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "":
	case "off", "aus":
		hide = true
	case "on", "an":
		hide = false
	default:
		a.msg = "focus: an oder aus"
		return
	}
	a.hideThinking = hide
	a.ai.hideThinking = hide
	a.ai.roots = buildTree(a.ai.sess, hide)
	a.aiRebuild()
	if hide {
		a.msg = "Denken aus"
	} else {
		a.msg = "Denken an"
	}
}
