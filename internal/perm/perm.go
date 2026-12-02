// Package perm remembers what an agent may do without being asked again.
//
// The Agent Client Protocol only offers "allow once" and "reject once" (measured
// against hermes acp 0.22.5: optionIds allow_once and deny). A wider "in this
// session" or "always" is therefore our own decision, kept here and answered to
// the agent as a plain allow_once. That is the honest split: the agent knows
// nothing about our scopes, we do.
package perm

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Scope is how long a grant lasts.
type Scope int

const (
	// Once is one action only: nothing is stored.
	Once Scope = iota
	// Session lasts until st ends.
	Session
	// Always is written to disk and holds for every future run.
	Always
)

// Store holds session grants in memory and always-grants in a file.
type Store struct {
	Path string

	mu     sync.Mutex
	always map[string]Grant
	sess   map[string]bool
}

// Grant is one remembered allowance.
type Grant struct {
	Key  string    `json:"key"`
	When time.Time `json:"when"`
}

// Key names one kind of action: the tool and its target. A write to a file is
// not the same as a shell command, and a shell command is not the same as the
// next one.
func Key(harness, tool, target string) string {
	return harness + "|" + tool + "|" + target
}

// Allowed reports whether the key is granted for this session or for good.
func (s *Store) Allowed(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sess != nil && s.sess[key] {
		return true
	}
	if s.always == nil {
		s.load()
	}
	_, ok := s.always[key]
	return ok
}

// Grant records a decision.
func (s *Store) Grant(key string, scope Scope) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch scope {
	case Session:
		if s.sess == nil {
			s.sess = map[string]bool{}
		}
		s.sess[key] = true
	case Always:
		if s.always == nil {
			s.load()
		}
		s.always[key] = Grant{Key: key, When: time.Now()}
		s.save()
	}
}

// RevokeAll forgets every always-grant.
func (s *Store) RevokeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.always = map[string]Grant{}
	s.sess = nil
	s.save()
}

// Keys lists what is granted for good.
func (s *Store) Keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.always == nil {
		s.load()
	}
	out := make([]string, 0, len(s.always))
	for k := range s.always {
		out = append(out, k)
	}
	return out
}

func (s *Store) load() {
	s.always = map[string]Grant{}
	if s.Path == "" {
		return
	}
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		return
	}
	var list []Grant
	if json.Unmarshal(raw, &list) != nil {
		return
	}
	for _, g := range list {
		s.always[g.Key] = g
	}
}

func (s *Store) save() {
	if s.Path == "" {
		return
	}
	list := make([]Grant, 0, len(s.always))
	for _, g := range s.always {
		list = append(list, g)
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return
	}
	os.WriteFile(s.Path, raw, 0o644)
}
