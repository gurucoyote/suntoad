package keymap

// Result describes the outcome of feeding one key to a Dispatcher.
type Result int

const (
	// ResultUnhandled means no binding matched; the caller decides what to do.
	ResultUnhandled Result = iota
	// ResultHandled means a command ran to completion.
	ResultHandled
	// ResultWaiting means a prefix matched and a pending state is open.
	ResultWaiting
	// ResultCancelled means a pending state was discarded by Esc.
	ResultCancelled
)

// maxCountDigits caps how many digits a repeat count may collect, so that the
// value stays a sane int and an accidental key press cannot overflow it.
const maxCountDigits = 9

// Dispatcher turns a stream of keys into command invocations against one mode
// of a Keymap. It is not safe for concurrent use.
type Dispatcher struct {
	km          *Keymap
	mode        Mode
	node        *entry     // open pending state, nil when none
	arg         ArgCommand // open argument state, nil when none
	countDigits string     // digits typed so far, "" when no count is being built
}

// NewDispatcher returns a Dispatcher for km, starting in ModeNormal with no
// pending state and no count.
func NewDispatcher(km *Keymap) *Dispatcher {
	return &Dispatcher{km: km, mode: ModeNormal}
}

// SetMode switches to m and discards any open pending or argument state and any
// count being built.
func (d *Dispatcher) SetMode(m Mode) {
	d.mode = m
	d.node = nil
	d.arg = nil
	d.countDigits = ""
}

// Mode reports the active mode.
func (d *Dispatcher) Mode() Mode {
	return d.mode
}

// Reset discards any open pending or argument state and any count being built.
func (d *Dispatcher) Reset() {
	d.node = nil
	d.arg = nil
	d.countDigits = ""
}

// isCountKey reports whether k is a registered count digit.
func (d *Dispatcher) isCountKey(k Key) bool {
	return d.km != nil && d.km.countKeys[k]
}

// countDigitValue returns the numeric value of a digit key and whether the key
// is a digit at all.
func countDigitValue(k Key) (int, bool) {
	if k.Code != KeyRune || k.Rune < '0' || k.Rune > '9' {
		return 0, false
	}
	return int(k.Rune - '0'), true
}

// countValue returns the repeat count typed so far, or 1 when none was typed.
func (d *Dispatcher) countValue() int {
	if d.countDigits == "" {
		return 1
	}
	n := 0
	for _, r := range d.countDigits {
		n = n*10 + int(r-'0')
	}
	if n < 1 {
		return 1
	}
	return n
}

// Feed processes one key and reports what happened.
//
// Esc always wins: with a pending state open it cancels it (ResultCancelled),
// otherwise it is unhandled. With an argument state open the key is handed to
// the waiting command, and Esc cancels instead of being passed on.
//
// A key matching the open pending state continues the sequence; a key that does
// not match discards the pending state and is looked up again at the root
// (redeliver). An intermediate node with no command yet opens a pending state
// (ResultWaiting). A node with a command but no children runs it and reports
// ResultHandled. A node with both runs its command and stays open only when the
// command returns waitMore=true. A node with an argument command opens the
// argument state (ResultWaiting). Any error returned by a command is passed
// through unchanged together with its result.
func (d *Dispatcher) Feed(k Key) (Result, error) {
	if d.arg != nil {
		return d.feedArg(k)
	}

	if d.isCountKey(k) {
		if value, ok := countDigitValue(k); ok && (d.countDigits != "" || value != 0) {
			if len(d.countDigits) < maxCountDigits {
				d.countDigits += string(k.Rune)
			}
			return ResultWaiting, nil
		}
		// A leading zero is not a count: fall through so a binding for it (vim's
		// line start) still applies.
	}

	if k.Code == KeyEsc {
		d.clearCount()
		if d.node != nil {
			d.node = nil
			return ResultCancelled, nil
		}
		return ResultUnhandled, nil
	}

	base := d.node
	if base == nil {
		base = d.root()
		if base == nil {
			d.clearCount()
			return ResultUnhandled, nil
		}
	}

	child := base.children[k]
	if child == nil && d.node != nil {
		if arg := d.node.arg; arg != nil {
			// Hybrid node: k does not continue the sequence, so it is the
			// argument. Esc was already handled above and never arrives here.
			d.node = nil
			d.clearCount()
			return d.runArg(arg, k)
		}
		// Unmatched inside the pending state: discard it and redeliver at root.
		// The count belonged to that state, so it goes with it.
		d.node = nil
		d.clearCount()
		base = d.root()
		if base == nil {
			return ResultUnhandled, nil
		}
		child = base.children[k]
	}
	if child == nil {
		d.clearCount()
		return ResultUnhandled, nil
	}

	return d.advance(child)
}

// clearCount drops a repeat count being built.
func (d *Dispatcher) clearCount() {
	d.countDigits = ""
}

// runArg hands k to the argument command and keeps the state open only when the
// command asks for yet another key.
func (d *Dispatcher) runArg(cmd ArgCommand, k Key) (Result, error) {
	res, err := cmd(k)
	if res == ResultWaiting {
		d.arg = cmd
	} else {
		d.arg = nil
	}
	return res, err
}

// feedArg hands one key to the open argument command. Esc cancels the state
// instead of being passed on; a command asking for yet another key
// (ResultWaiting) keeps the state open, anything else closes it.
func (d *Dispatcher) feedArg(k Key) (Result, error) {
	cmd := d.arg
	if k.Code == KeyEsc {
		d.arg = nil
		return ResultCancelled, nil
	}
	return d.runArg(cmd, k)
}

// advance applies the step rule for a matched child node.
func (d *Dispatcher) advance(child *entry) (Result, error) {
	if child.arg != nil {
		if len(child.children) == 0 {
			// Plain argument command: the next key is its argument.
			d.clearCount()
			d.node = nil
			d.arg = child.arg
			return ResultWaiting, nil
		}
		// Hybrid node: it carries an argument command AND continuations. A
		// matching child wins, any other key becomes the argument. Keep the
		// node open so the next key can be routed either way.
		d.clearCount()
		d.node = child
		return ResultWaiting, nil
	}

	hasCmd := child.run != nil
	hasKids := len(child.children) > 0

	if !hasCmd {
		// Intermediate node: only opens a pending state. A count typed so far
		// stays alive, which is what makes "3dd" reach the command with 3.
		d.node = child
		return ResultWaiting, nil
	}

	// The count is spent only when the command completes: a command that keeps
	// the node open (the first "d" of "dd") leaves it in place.
	count := d.countValue()
	waitMore, err := child.run(count)
	if err != nil {
		d.clearCount()
		d.node = nil
		return ResultHandled, err
	}
	if hasKids && waitMore {
		d.node = child
		return ResultWaiting, nil
	}
	d.clearCount()
	d.node = nil
	return ResultHandled, nil
}

// root returns the binding root of the active mode, or nil when absent.
func (d *Dispatcher) root() *entry {
	if d.km == nil || d.km.modes == nil {
		return nil
	}
	return d.km.modes[d.mode]
}
