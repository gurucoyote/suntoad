package main

import "strings"

// setFocus hides or shows everything on the conversation page that is not the
// conversation itself: thoughts, tool calls, their outputs. The blocks stay in
// the session; the page leaves them out, so a reader who only wants what was
// said does not have to fold anything (Martin, 04.12.).
//
// ":focus" alone toggles. ":focus off" (or "aus") shows only the conversation,
// ":focus on" (or "an") brings every block back - Martin's words.
func (a *app) setFocus(arg string) {
	if a.ai == nil {
		a.msg = "kein Gespräch offen"
		return
	}
	hide := !a.ai.hideMeta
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
	a.hideMeta = hide
	a.ai.hideMeta = hide
	a.ai.roots = buildTree(a.ai.sess, hide)
	a.aiRebuild()
	if hide {
		a.msg = "nur Gespräch"
	} else {
		a.msg = "alles an"
	}
}
