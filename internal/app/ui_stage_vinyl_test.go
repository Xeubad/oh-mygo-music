package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
)

// 换句后黑胶的高亮和取词窗口必须跟着播放位置走，不能停在首句。
func TestVinylHighlightFollowsPlayhead(t *testing.T) {
	a := newTestApp()
	lines := stageListTestLines()
	current := 0
	tt := ui.NewTester(func(c *ui.Context) {
		stageListTestView(c, a, stageFrame{style: "vinyl", lines: lines, current: current,
			pos: lines[current].At, motion: 1})
	}, 900, 560)
	tt.Frame()
	if a.stageVinyl.shown != 0 {
		t.Fatalf("first line shown as %d", a.stageVinyl.shown)
	}
	current = 4
	tt.Frame()
	if a.stageVinyl.shown != 4 {
		t.Fatalf("highlight stuck at line %d, want 4", a.stageVinyl.shown)
	}
}

// 唱词、入场和缩回期间连续刷新；句间空隙只等到下一句。
func TestVinylFrameDelay(t *testing.T) {
	lines := []lyrics.Line{
		{At: time.Second, End: 3 * time.Second, Text: "山海"},
		{At: 5 * time.Second, End: 7 * time.Second, Text: "星光"},
	}
	plain := &stageVinylRow{index: 0}
	for _, c := range []struct {
		name string
		row  *stageVinylRow
		pos  time.Duration
		want time.Duration
	}{
		{"整句填色中", plain, 2 * time.Second, time.Second / 30},
		{"句间空隙", plain, 4 * time.Second, time.Second},
		{"入场抬升", plain, 1100 * time.Millisecond, time.Second / 30},
	} {
		got := vinylFrameDelay(stageFrame{lines: lines, pos: c.pos, motion: 1}, c.row)
		if c.want == time.Second {
			if got < 900*time.Millisecond || got > time.Second {
				t.Errorf("%s: wait %s", c.name, got)
			}
			continue
		}
		if got != c.want {
			t.Errorf("%s: wait %s, want %s", c.name, got, c.want)
		}
	}
	worded := &stageVinylRow{index: 0, words: []stageListWord{{start: time.Second, end: 2 * time.Second}}}
	if got := vinylFrameDelay(stageFrame{lines: lines, pos: 1500 * time.Millisecond, motion: 1}, worded); got != time.Second/30 {
		t.Errorf("唱歌中 wait %s", got)
	}
	if got := vinylFrameDelay(stageFrame{lines: lines, pos: 3 * time.Second, motion: 1}, worded); got < 300*time.Millisecond {
		t.Errorf("缩回后仍按帧刷新: wait %s", got)
	}
	if got := vinylFrameDelay(stageFrame{lines: lines, pos: 2 * time.Second, motion: 0}, worded); got != time.Second {
		t.Errorf("减少动态效果时 wait %s", got)
	}
}
