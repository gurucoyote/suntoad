package docxhtml

// Exit codes, the same shape as chen: 0 in order, 1 error, 2 wrong call,
// 3 refused. A refusal is a decision of the tool, not a mistake by the caller -
// an edit that would move text into the wrong cell, or writing in place.

import (
	"errors"
	"fmt"
	"strings"
)

type refused struct{ msg string }

func (r refused) Error() string { return r.msg }

// refusal marks an error as a deliberate "no".
func refusal(format string, a ...any) error {
	return refused{msg: fmt.Sprintf(format, a...)}
}

// exitCode maps an error to the code the shell sees.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if _, ok := errors.AsType[refused](err); ok {
		return 3
	}
	if strings.HasPrefix(err.Error(), "usage:") || strings.Contains(err.Error(), "unknown command") ||
		strings.Contains(err.Error(), "no such flag") || strings.Contains(err.Error(), "flag provided but not defined") {
		return 2
	}
	return 1
}
