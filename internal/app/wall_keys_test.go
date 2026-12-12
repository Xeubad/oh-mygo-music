package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 方向键把焦点移到相邻的卡，Enter 展开它，鼠标按下后键盘焦点让回指针。
func TestWallKeyboardNavigation(t *testing.T) {
	a, tt := wallApp(t, 12, 0)
	ws := &a.wallState
	if ws.focusSet {
		t.Fatal("the wall had keyboard focus before any key")
	}
	center := func(ref wallRef) (float64, float64) {
		cells := ws.cellsAt(ref.bx, ref.by)
		r := wallWorldF(ref.bx, ref.by, cells[ref.slot], ws.pitch, ws.gap)
		return float64(r.X + r.W/2), float64(r.Y + r.H/2)
	}
	tt.Key(0, ui.KeyRight)
	tt.Advance(200 * time.Millisecond)
	if !ws.focusSet || !ws.focus.ok {
		t.Fatal("Right did not enter the wall")
	}
	firstX, _ := center(ws.focus)
	tt.Key(0, ui.KeyRight)
	tt.Advance(200 * time.Millisecond)
	nextX, _ := center(ws.focus)
	if nextX <= firstX {
		t.Fatalf("Right moved the focus from x=%.0f to x=%.0f, not right", firstX, nextX)
	}
	// Enter 展开选中的那张卡。
	if ws.expanded && ws.expID == ws.focusID {
		t.Fatal("the focused card was already the open one")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !ws.expanded || ws.expID != ws.focusID {
		t.Fatalf("Enter expanded %d (open %v), want the focused %d", ws.expID, ws.expanded, ws.focusID)
	}
	// 按下指针后，墙交还给鼠标。
	tt.Press(ui.Point{X: 600, Y: 400}, 0)
	if ws.focusSet {
		t.Fatal("the pointer did not take the wall back from the keyboard")
	}
}
