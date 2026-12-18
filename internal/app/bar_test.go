package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// The player bar's buttons swell under the pointer, give as they are pressed,
// and still take the click that follows.
func TestBarButtonsSwellAndGive(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "甲", "乙"), song("2", "丙", "丁")})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	run := func(n int) {
		for i := 0; i < n; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	for _, label := range []string{T("Shuffle"), T("Previous"), T("Play/Pause"), T("Next"), T("Repeat"), T("Queue"), T("More playback options")} {
		idle, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %s button", label)
		}
		tt.MoveTo(ui.Point{X: 5, Y: 5})
		run(20)
		if err := tt.Hover(label); err != nil {
			t.Fatal(err)
		}
		run(12)
		hover, _ := tt.Find(label)
		if hover.W <= idle.W {
			t.Errorf("%s: hovering did not swell it: %v then %v", label, idle, hover)
		}
		tt.PressButton(hover.Center(), 0, 1)
		run(12)
		press, _ := tt.Find(label)
		if press.W >= hover.W {
			t.Errorf("%s: pressing did not give: %v then %v", label, hover, press)
		}
		tt.ReleaseButton(press.Center(), 0)
		run(20)
		if label == T("Shuffle") && !a.pl.Shuffle() {
			t.Errorf("%s: the click after the press did not arrive", label)
		}
	}
}
