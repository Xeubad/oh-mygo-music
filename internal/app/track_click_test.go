package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 旧飞行动画会经过相邻行，连续点歌必须立即命中第二首且不能重排列表。
func TestConsecutiveTrackClicks(t *testing.T) {
	a, pl := sourceApp(t)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	for _, tr := range pl.Tracks[:2] {
		if err := tt.Click(tr.Name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if cur := a.pl.Current(); !sameTrack(cur, &tr) {
			t.Fatalf("got %v, want %s", cur, tr.Name)
		}
	}
}
