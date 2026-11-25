// Package keymap provides a small, dependency-free key binding and dispatching
// layer.
//
// # Purpose
//
// The package maps key presses (runes and named keys, optionally carrying
// modifier flags) to commands. Bindings are grouped per mode (normal, insert,
// visual, ...), and a Dispatcher turns a stream of key presses into command
// invocations. Multi-key sequences such as "dd" or "gg" are modelled as chains
// of nodes, and a command may ask the dispatcher to keep a pending state open
// (waitMore) so that a single key can both start an immediate action and open a
// longer sequence.
//
// # Scope and boundaries
//
// This package knows nothing about terminals or user interfaces. It performs no
// I/O, never reads from any input device and produces no output. It depends on
// nothing beyond the Go standard library. Turning real input into Key values and
// interpreting the returned Result (rendering, editing, side effects) is the
// caller's responsibility.
package keymap
