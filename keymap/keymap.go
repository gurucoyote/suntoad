package keymap

// Mode selects one binding table. Several modes may be registered on the same
// Keymap; a Dispatcher acts on exactly one at a time.
type Mode string

const (
	ModeNormal Mode = "normal"
	ModeInsert Mode = "insert"
	ModeVisual Mode = "visual"
	// ModeEdit is the editing table of the browser (suntoad-5ah.8): motions and
	// line operations on the file's own lines, with repeat counts.
	ModeEdit Mode = "edit"
)

// Command is executed when a binding is completed. count is the repeat count
// supplied by the dispatcher: 1 when no digits were typed, otherwise the number
// built from the registered count digits. When the command returns waitMore=true
// the dispatcher keeps the matched node open as a pending state, so a following
// key may extend the sequence; returning false closes the state.
type Command func(count int) (waitMore bool, err error)

// ArgCommand is a command that needs one more key press as its argument, the way
// f and t need a target character. The argument is passed in unchanged, so the
// command decides whether it accepts it.
//
// The step it returns is read like a Result: ResultHandled when it acted,
// ResultWaiting when it wants yet another key, ResultCancelled when it refuses
// the argument and closes the state.
//
// A node may carry an argument command and further sequences at the same time
// (BindArg plus Add): a key that continues a sequence wins, any other key becomes
// the argument. That is how one key can be a prefix (f then z starts a prompt)
// and an argument command (f then any other character) at once.
type ArgCommand func(arg Key) (Result, error)

// entry is one node of a binding tree. A node either carries a command, an
// argument command, has children, or a combination. The root node of a mode
// carries no command.
type entry struct {
	run      Command
	arg      ArgCommand
	children map[Key]*entry
}

// Keymap holds the binding trees of all registered modes.
type Keymap struct {
	modes map[Mode]*entry
	// countKeys holds the keys that build a repeat count (the digits of "3j").
	// Empty when the caller did not ask for counts.
	countKeys map[Key]bool
}

// New returns an empty, ready-to-use Keymap.
func New() *Keymap {
	return &Keymap{modes: make(map[Mode]*entry)}
}

// SetCountDigits registers keys that build a repeat count when pressed before a
// binding, the way "3j" or "d2d" do. The keys must be runes between '0' and '9'.
//
// The digit with value 0 may only extend a count, never start one: a leading
// zero is left to the caller's own binding, which is how vim keeps "0" available
// as a motion. Without this call no key counts as a digit.
func (km *Keymap) SetCountDigits(keys ...Key) {
	km.countKeys = make(map[Key]bool, len(keys))
	for _, k := range keys {
		km.countKeys[k] = true
	}
}

// AddMode registers mode with an empty root node. Calling it again for an
// already registered mode is a no-op and keeps existing bindings intact.
func (km *Keymap) AddMode(mode Mode) {
	if km.modes == nil {
		km.modes = make(map[Mode]*entry)
	}
	if _, ok := km.modes[mode]; !ok {
		km.modes[mode] = &entry{}
	}
}

// Bind maps a single key to cmd in mode. Binding an already bound key replaces
// its command but keeps any children created by an earlier Add, so a key can
// carry an immediate command and still open a longer sequence.
func (km *Keymap) Bind(mode Mode, k Key, cmd Command) {
	node := km.root(mode)
	if node.children == nil {
		node.children = make(map[Key]*entry)
	}
	child, ok := node.children[k]
	if !ok {
		child = &entry{}
		node.children[k] = child
	}
	child.run = cmd
}

// Add maps the key sequence keys to cmd in mode. The command lives on the last
// node of the chain; intermediate nodes only wait. Re-adding the same sequence
// replaces the command on the last node and preserves anything already below it.
func (km *Keymap) Add(mode Mode, keys []Key, cmd Command) {
	if len(keys) == 0 {
		return
	}
	node := km.root(mode)
	for i, k := range keys {
		if node.children == nil {
			node.children = make(map[Key]*entry)
		}
		child, ok := node.children[k]
		if !ok {
			child = &entry{}
			node.children[k] = child
		}
		if i == len(keys)-1 {
			child.run = cmd
		}
		node = child
	}
}

// BindArg maps key to a command that takes the next key press as its argument in
// mode. Feeding key opens the argument state (ResultWaiting); the next key is
// handed to cmd. Esc cancels the state instead of being passed on.
//
// A node carrying an argument command does not also run a plain command: when
// both are set, the argument command wins. Sequences added below the same node
// (Add) are tried first, though, so a key can be a prefix and an argument command
// at once (see ArgCommand).
func (km *Keymap) BindArg(mode Mode, k Key, cmd ArgCommand) {
	node := km.root(mode)
	if node.children == nil {
		node.children = make(map[Key]*entry)
	}
	child, ok := node.children[k]
	if !ok {
		child = &entry{}
		node.children[k] = child
	}
	child.arg = cmd
}

// AddArg maps the key sequence keys to an argument command in mode. The command
// lives on the last node of the chain. The first len(keys)-1 keys build the
// sequence prefix; the last key opens the argument state and the very next key
// press is handed to cmd as its argument. Esc cancels the state instead of
// being passed on.
//
// The difference from BindArg is that the argument command lives at the end of a
// multi-key sequence (e.g. d, i then the text-object key) rather than right after
// a single key. Both AddArg and Add are allowed under the same prefix: a child
// sequence wins, any other key becomes the argument. That is how "diw" and
// "di{" etc. coexist.
func (km *Keymap) AddArg(mode Mode, keys []Key, cmd ArgCommand) {
	if len(keys) == 0 {
		return
	}
	if len(keys) == 1 {
		// Degenerate case: single-key AddArg behaves like BindArg.
		km.BindArg(mode, keys[0], cmd)
		return
	}
	// Build the chain. Set the argument command on the last node
	// (the "i" node of "d i").
	nodes := make([]*entry, len(keys))
	nodes[0] = km.root(mode)
	for i, k := range keys {
		if nodes[i].children == nil {
			nodes[i].children = make(map[Key]*entry)
		}
		child, ok := nodes[i].children[k]
		if !ok {
			child = &entry{}
			nodes[i].children[k] = child
		}
		if i == len(keys)-1 {
			child.arg = cmd
		}
		if i < len(keys)-1 {
			nodes[i+1] = child
		}
	}
}

// root returns the root node of mode, registering the mode on first use.
func (km *Keymap) root(mode Mode) *entry {
	km.AddMode(mode)
	return km.modes[mode]
}
