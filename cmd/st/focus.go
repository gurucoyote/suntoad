package main

import "strings"

// ":focus" alone toggles. ":focus off" shows only the conversation,
// ":focus on" brings every block back.
func (a *app) setFocus(arg string) {
	if a.ai == nil {
		a.msg = "no conversation open"
		return
	}
	hide := !a.ai.hideMeta
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "":
	case "off":
		hide = true
	case "on":
		hide = false
	default:
		a.msg = "focus: on or off"
		return
	}
	a.hideMeta = hide
	a.ai.hideMeta = hide
	a.ai.roots = buildTree(a.ai.sess, hide)
	a.aiRebuild()
	if hide {
		a.msg = "conversation only"
	} else {
		a.msg = "all on"
	}
}
