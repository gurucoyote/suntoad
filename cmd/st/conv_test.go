package main

import (
	"testing"

	"github.com/gurucoyote/suntoad/internal/browser"
)

// TestPutPageKeepsTheConversation: every rebuild of an agent page used to
// replace the whole buffer struct, which silently detached the running agent -
// the second conversation then lost the first one's connection.
func TestPutPageKeepsTheConversation(t *testing.T) {
	c := &conversation{live: &liveState{target: "hermes"}}
	a := &app{cur: 0, bufs: []*buffer{{page: browser.BuiltPage("alt", nil), conv: c}}}
	a.putPage(browser.BuiltPage("new", nil), "new")
	if a.bufs[0].conv != c {
		t.Fatal("das Gespräch fiel beim Neuzeichnen weg")
	}
	if a.bufs[0].name != "new" || a.bufs[0].page == nil {
		t.Fatal("die neue Seite steht nicht im Puffer")
	}
}

// TestRunningIDsSeesEveryBuffer: with two conversations at once the list must
// mark both as running here, not only the one in front.
func TestRunningIDsSeesEveryBuffer(t *testing.T) {
	one := &liveState{target: "hermes", sid: "hermes-1"}
	two := &liveState{target: "lait", sid: "lait-1"}
	a := &app{cur: 1, bufs: []*buffer{
		{page: browser.BuiltPage("eins", nil), conv: &conversation{live: one}},
		{page: browser.BuiltPage("zwei", nil), conv: &conversation{live: two}},
		{page: browser.BuiltPage("drei", nil)},
	}}
	ids := a.runningIDs()
	if !ids["hermes-1"] || !ids["lait-1"] {
		t.Fatalf("laufende Kennungen: %v", ids)
	}
	if len(ids) != 2 {
		t.Fatalf("%d Kennungen, want 2", len(ids))
	}
}
