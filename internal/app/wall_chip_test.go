package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 当前歌被拖出视口后，顶部胶囊变成「正在播放：歌名」，点一下回到它。
func TestWallNowPlayingChip(t *testing.T) {
	a, tt := wallApp(t, 24, 0)
	label := Tf("Now playing: %s", a.pl.Current().Name)
	if tt.HasText(label) {
		t.Fatal("the way back showed while the playing card was in view")
	}
	tt.Scroll(ui.Point{X: 600, Y: 400}, -4000, 0)
	tt.Frame()
	if !tt.HasText(label) {
		t.Fatalf("no way back after the playing card left the view: %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tt.HasText(label) {
		t.Fatal("the way back stayed after returning to the playing card")
	}
}
