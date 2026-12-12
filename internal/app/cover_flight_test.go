package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 点歌时行封面飞向播放栏，飞完自己停下。
func TestCoverFlightFromRow(t *testing.T) {
	a, pl := sourceApp(t)
	a.playTrackFrom(pl.Name, pl.Tracks, 0)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	r, ok := tt.Find("乙")
	if !ok || r.W == 0 {
		t.Fatalf("no row for the second song: %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	f := a.coverFlight
	if f == nil {
		t.Fatal("clicking a row started no cover flight")
	}
	if f.from.W <= 0 || f.to.W <= 0 {
		t.Fatalf("flight from %+v to %+v", f.from, f.to)
	}
	tt.Advance(400 * time.Millisecond)
	if a.coverFlight != nil {
		t.Fatal("the cover flight did not end")
	}
}
