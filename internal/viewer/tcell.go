package viewer

import (
	"fmt"

	"github.com/gdamore/tcell/v2"

	uiwidth "github.com/gurucoyote/suntoad/internal/ui/width"
)

// RenderScreen draws the viewer using a tcell screen and positions the cursor.
func (v *Viewer) RenderScreen(screen tcell.Screen) error {
	if screen == nil {
		return fmt.Errorf("invalid screen")
	}
	width, height := screen.Size()
	if width <= 0 || height <= 0 {
		return fmt.Errorf("invalid terminal size")
	}
	// With nothing reserved the last row belongs to the status line; with a
	// block reserved (the input line) that block takes the bottom rows and the
	// status line steps aside.
	contentHeight := max(height-1, 1)
	if v.ReservedRows > 0 {
		contentHeight = max(height-v.ReservedRows, 1)
	}

	v.ensureVisible(width, contentHeight)
	v.EnsureBounds()

	// Only the rows below the drawn content are blanked, not the whole screen.
	// screen.Clear() marks every cell dirty, which defeats tcell's cell diff and
	// repaints the whole screen on every frame - measured, that makes the bytes
	// per keystroke grow with the document content. Setting the unused rows to spaces
	// keeps the screen correct while letting Show() emit only the delta.
	endRow := min(v.TopRow+contentHeight, len(v.Lines))
	for row := endRow; row < v.TopRow+contentHeight; row++ {
		targetRow := row - v.TopRow
		for col := range width {
			screen.SetContent(col, targetRow, ' ', nil, tcell.StyleDefault)
		}
	}

	for row := v.TopRow; row < endRow; row++ {
		line := v.Lines[row]
		targetRow := row - v.TopRow
		for col := range width {
			idx := v.LeftCol + col
			ch := rune(' ')
			style := tcell.StyleDefault
			if v.cellInSelection(row, idx) {
				style = style.Foreground(tcell.ColorBlack).Background(tcell.ColorWhite)
			}
			if idx >= 0 && idx < len(line) {
				ch = line[idx]
			}
			screen.SetContent(col, targetRow, ch, nil, style)
		}
	}

	if v.ReservedRows == 0 {
		status := v.statusLineText(width)
		status = uiwidth.PadOrTrim(status, width)
		// No colour anywhere: the reader hears, he does not see, and a style
		// change makes the terminal report the row as changed (Martin, 04.12.).
		statusStyle := tcell.StyleDefault
		for col, ch := range []rune(status) {
			if col >= width {
				break
			}
			screen.SetContent(col, contentHeight, ch, nil, statusStyle)
		}
	}

	cursorRow := v.CursorRow - v.TopRow
	cursorCol := v.CursorCol - v.LeftCol
	if cursorRow < 0 {
		cursorRow = 0
	}
	if cursorCol < 0 {
		cursorCol = 0
	}
	if cursorRow >= contentHeight {
		cursorRow = contentHeight - 1
	}
	if cursorCol >= width {
		cursorCol = width - 1
	}
	screen.ShowCursor(cursorCol, cursorRow)
	return nil
}
