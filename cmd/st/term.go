package main

// A terminal for the shell buffer: a PTY master and a screen that understands
// the control sequences a program sends. Without a PTY a program that asks the
// terminal something - vim, less, a password prompt - cannot run at all
// (suntoad-z3s). The PTY is opened with plain system calls, so no dependency
// comes in; the calls are Linux's.

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// openPTY returns the master side and the path of the slave.
func openPTY() (*os.File, string, error) {
	fd, err := syscall.Open("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, "", err
	}
	var unlock int32
	if err := ioctl(fd, syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); err != nil {
		syscall.Close(fd)
		return nil, "", err
	}
	var n uint32
	if err := ioctl(fd, syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n))); err != nil {
		syscall.Close(fd)
		return nil, "", err
	}
	return os.NewFile(uintptr(fd), "ptmx"), "/dev/pts/" + strconv.Itoa(int(n)), nil
}

func ioctl(fd int, req uintptr, arg uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, arg); errno != 0 {
		return errno
	}
	return nil
}

// setWindow tells the terminal how big it is, which is what a full-screen
// program asks for.
func setWindow(f *os.File, rows, cols int) {
	ws := struct{ Row, Col, X, Y uint16 }{uint16(rows), uint16(cols), 0, 0}
	_ = ioctl(int(f.Fd()), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
}

// quietSlave turns the echo off: st writes the command itself and shows it as
// the heading of the run, so the terminal must not send it back a second time.
func quietSlave(f *os.File) {
	var t syscall.Termios
	fd := int(f.Fd())
	if err := ioctl(fd, syscall.TCGETS, uintptr(unsafe.Pointer(&t))); err != nil {
		return
	}
	t.Lflag &^= syscall.ECHO | syscall.ECHONL
	_ = ioctl(fd, syscall.TCSETS, uintptr(unsafe.Pointer(&t)))
}

// termScreen is the picture a full-screen program draws: rows of cells, with
// the cursor, wrapped text and the sequences vim and less actually send.
type termScreen struct {
	rows, cols int
	cells      [][]rune
	row, col   int
	wrapNext   bool
}

func newTermScreen(rows, cols int) *termScreen {
	if rows < 4 {
		rows = 4
	}
	if cols < 20 {
		cols = 20
	}
	t := &termScreen{rows: rows, cols: cols}
	t.clear()
	return t
}

func (t *termScreen) clear() {
	t.cells = make([][]rune, t.rows)
	for i := range t.cells {
		t.cells[i] = blankLine(t.cols)
	}
	t.row, t.col = 0, 0
	t.wrapNext = false
}

func blankLine(n int) []rune {
	l := make([]rune, n)
	for i := range l {
		l[i] = ' '
	}
	return l
}

// Feed reads the bytes a program sent. Printable text goes into cells; known
// control sequences move the cursor or clear; unknown ones are dropped, because
// a screenreader gets nothing from them.
func (t *termScreen) Feed(b []byte) {
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == 0x1b:
			i = t.escape(b, i)
		case c == '\r':
			t.col, t.wrapNext = 0, false
		case c == '\n':
			t.lineFeed()
			t.wrapNext = false
		case c == '\b':
			if t.col > 0 {
				t.col--
			}
			t.wrapNext = false
		case c == '\t':
			next := (t.col/8 + 1) * 8
			if next >= t.cols {
				next = t.cols - 1
			}
			t.col = next
		case c == 0x07, c == 0x0e, c == 0x0f:
			// bell, shift out, shift in: nothing to show
		case c < 0x20:
			// other control characters are dropped
		default:
			if t.wrapNext {
				t.col, t.wrapNext = 0, false
				t.lineFeed()
			}
			if t.row < t.rows && t.col < t.cols {
				t.cells[t.row][t.col] = rune(c)
			}
			if t.col == t.cols-1 {
				t.wrapNext = true
			} else {
				t.col++
			}
		}
	}
}

func (t *termScreen) lineFeed() {
	if t.row < t.rows-1 {
		t.row++
		return
	}
	copy(t.cells, t.cells[1:])
	t.cells[t.rows-1] = blankLine(t.cols)
}

// escape handles ESC at index i and returns the index of its last byte. A bare
// ESC followed by text is consumed as a two-byte sequence, as terminals do.
func (t *termScreen) escape(b []byte, i int) int {
	if i+1 >= len(b) {
		return i
	}
	switch b[i+1] {
	case '[':
		j := i + 2
		for j < len(b) && !(b[j] >= 0x40 && b[j] <= 0x7e) {
			j++
		}
		if j >= len(b) {
			return len(b) - 1
		}
		t.csi(string(b[i+2:j]), b[j])
		return j
	case ']':
		// OSC: title and the like, ends with BEL or ESC \
		j := i + 2
		for j < len(b) {
			if b[j] == 0x07 {
				return j
			}
			if b[j] == 0x1b && j+1 < len(b) && b[j+1] == '\\' {
				return j + 1
			}
			j++
		}
		return len(b) - 1
	case '(', ')', '*', '+':
		if i+2 < len(b) {
			return i + 2
		}
		return len(b) - 1
	case '7', '8', 'M', 'E', 'D', 'c':
		switch b[i+1] {
		case 'M':
			if t.row > 0 {
				t.row--
			}
		case 'E':
			t.col = 0
			t.lineFeed()
		case 'c':
			t.clear()
		}
		return i + 1
	}
	if i+1 < len(b) {
		return i + 1
	}
	return i
}

// csi applies a CSI sequence: params and the final byte.
func (t *termScreen) csi(params string, final byte) {
	params = strings.TrimLeft(params, "?>=!")
	nums := []int{}
	if params != "" {
		for _, p := range strings.Split(params, ";") {
			n, err := strconv.Atoi(strings.TrimLeft(p, "?>=!"))
			if err != nil {
				n = 0
			}
			nums = append(nums, n)
		}
	}
	arg := func(i, def int) int {
		if i < len(nums) && nums[i] > 0 {
			return nums[i]
		}
		return def
	}
	switch final {
	case 'H', 'f':
		t.row = clamp(arg(0, 1)-1, 0, t.rows-1)
		t.col = clamp(arg(1, 1)-1, 0, t.cols-1)
		t.wrapNext = false
	case 'A':
		t.row = clamp(t.row-arg(0, 1), 0, t.rows-1)
	case 'B':
		t.row = clamp(t.row+arg(0, 1), 0, t.rows-1)
	case 'C':
		t.col = clamp(t.col+arg(0, 1), 0, t.cols-1)
	case 'D':
		t.col = clamp(t.col-arg(0, 1), 0, t.cols-1)
	case 'G':
		t.col = clamp(arg(0, 1)-1, 0, t.cols-1)
	case 'd':
		t.row = clamp(arg(0, 1)-1, 0, t.rows-1)
	case 'K':
		switch arg(0, 0) {
		case 1:
			for c := 0; c <= t.col && c < t.cols; c++ {
				t.cells[t.row][c] = ' '
			}
		case 2:
			t.cells[t.row] = blankLine(t.cols)
		default:
			for c := t.col; c < t.cols; c++ {
				t.cells[t.row][c] = ' '
			}
		}
	case 'J':
		switch arg(0, 0) {
		case 1:
			for r := 0; r < t.row; r++ {
				t.cells[r] = blankLine(t.cols)
			}
			for c := 0; c <= t.col && c < t.cols; c++ {
				t.cells[t.row][c] = ' '
			}
		case 2, 3:
			t.clear()
		default:
			for c := t.col; c < t.cols; c++ {
				t.cells[t.row][c] = ' '
			}
			for r := t.row + 1; r < t.rows; r++ {
				t.cells[r] = blankLine(t.cols)
			}
		}
	case 'L':
		n := arg(0, 1)
		for k := 0; k < n; k++ {
			copy(t.cells[t.row+1:], t.cells[t.row:t.rows-1])
			t.cells[t.row] = blankLine(t.cols)
		}
	case 'M':
		n := arg(0, 1)
		for k := 0; k < n; k++ {
			copy(t.cells[t.row:], t.cells[t.row+1:])
			t.cells[t.rows-1] = blankLine(t.cols)
		}
	case 'P':
		n := arg(0, 1)
		row := t.cells[t.row]
		copy(row[t.col:], row[clamp(t.col+n, 0, t.cols):])
		for c := t.cols - n; c < t.cols; c++ {
			if c >= 0 {
				row[c] = ' '
			}
		}
	case 'X':
		n := arg(0, 1)
		for c := t.col; c < clamp(t.col+n, 0, t.cols); c++ {
			t.cells[t.row][c] = ' '
		}
	case 'S', 'T':
		// scroll up/down
		if final == 'S' {
			copy(t.cells, t.cells[1:])
			t.cells[t.rows-1] = blankLine(t.cols)
		} else {
			copy(t.cells[1:], t.cells[:t.rows-1])
			t.cells[0] = blankLine(t.cols)
		}
	}
	// SGR ('m') and every sequence not listed changes nothing visible.
}

// Rows returns the screen as lines, trailing blanks away, and drops empty lines
// at the bottom.
func (t *termScreen) Rows() []string {
	out := make([]string, 0, t.rows)
	for _, line := range t.cells {
		out = append(out, strings.TrimRight(string(line), " "))
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// String is for messages and tests.
func (t *termScreen) String() string { return strings.Join(t.Rows(), "\n") }
