package cdp

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// frameWithLength builds the first bytes of a websocket frame whose length
// field says n.
func frameWithLength(n uint64) []byte {
	out := []byte{0x82, 127} // FIN + text, 64-bit length follows
	var ext [8]byte
	binary.BigEndian.PutUint64(ext[:], n)
	return append(out, ext[:]...)
}

// TestReadFrameRefusesHugeLength: the length comes off the wire, so a broken or
// hostile peer could ask for an arbitrary buffer. One byte over the cap must be
// refused before anything is allocated.
func TestReadFrameRefusesHugeLength(t *testing.T) {
	const cap = 64 << 20
	cases := []struct {
		name string
		n    uint64
	}{
		{"one over the cap", cap + 1},
		{"a length that does not fit an int", 1 << 63},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			conn := &wsConn{br: bufio.NewReader(bytes.NewReader(frameWithLength(c.n)))}
			_, _, _, err := conn.readFrame()
			if err == nil {
				t.Fatalf("frame of %d bytes was accepted", c.n)
			}
			if !strings.Contains(err.Error(), "out of range") {
				t.Fatalf("error %q does not name the range", err)
			}
		})
	}
}

// TestReadFrameAcceptsSmallFrame keeps the guard from refusing real traffic.
func TestReadFrameAcceptsSmallFrame(t *testing.T) {
	in := []byte{0x81, 5, 'h', 'e', 'l', 'l', 'o'}
	conn := &wsConn{br: bufio.NewReader(bytes.NewReader(in))}
	fin, opcode, payload, err := conn.readFrame()
	if err != nil {
		t.Fatal(err)
	}
	if !fin || opcode != 0x1 || string(payload) != "hello" {
		t.Fatalf("fin %v opcode %x payload %q", fin, opcode, payload)
	}
}
