package keymap

import "testing"

// mustChild fails the test when node has no child registered for k.
func mustChild(t *testing.T, node *entry, k Key) *entry {
	t.Helper()
	if node == nil || node.children == nil {
		t.Fatalf("node has no children, want one for %v", k)
	}
	c, ok := node.children[k]
	if !ok {
		t.Fatalf("node has no child for key %v", k)
	}
	return c
}

func TestBindSingleKey(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { return false, nil })

	c := mustChild(t, km.modes[ModeNormal], Rune('x'))
	if c.run == nil {
		t.Fatalf("Bind() did not store a command on the node")
	}
	if len(c.children) != 0 {
		t.Fatalf("single bind must not create children, got %d", len(c.children))
	}
}

func TestAddSequenceBuildsChain(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) { return false, nil })

	first := mustChild(t, km.modes[ModeNormal], Rune('d'))
	if first.run != nil {
		t.Fatalf("first node of a sequence must not carry the command")
	}
	second := mustChild(t, first, Rune('d'))
	if second.run == nil {
		t.Fatalf("last node of a sequence must carry the command")
	}
}

func TestAddSequenceThenSingle(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	km.Add(ModeNormal, []Key{Rune('d'), Rune('d')}, func(int) (bool, error) { return false, nil })
	km.Bind(ModeNormal, Rune('d'), func(int) (bool, error) { return true, nil })

	first := mustChild(t, km.modes[ModeNormal], Rune('d'))
	if first.run == nil {
		t.Fatalf("bind after sequence must set the command on the existing node")
	}
	if child := mustChild(t, first, Rune('d')); child.run == nil {
		t.Fatalf("sequence child must survive a later bind of the same key")
	}
}

func TestRebindOverwrites(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	first, second := 0, 0
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { first++; return false, nil })
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { second++; return false, nil })

	c := mustChild(t, km.modes[ModeNormal], Rune('x'))
	if _, err := c.run(1); err != nil {
		t.Fatalf("stored command returned error: %v", err)
	}
	if first != 0 || second != 1 {
		t.Fatalf("rebind did not replace the command: first=%d second=%d", first, second)
	}
}

func TestAddModeIsIdempotent(t *testing.T) {
	km := New()
	km.AddMode(ModeNormal)
	km.Bind(ModeNormal, Rune('x'), func(int) (bool, error) { return false, nil })
	km.AddMode(ModeNormal) // must not wipe existing bindings

	if mustChild(t, km.modes[ModeNormal], Rune('x')).run == nil {
		t.Fatalf("AddMode() wiped existing bindings")
	}
}
