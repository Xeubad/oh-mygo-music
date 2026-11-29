package app

import (
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/music"
	"testing"
	"time"
)

// Classic 的真实逐词打点必须在词内连续刷新，词间则等待下一边界。
func TestClassicWordFrameDelay(t *testing.T) {
	row := &stageListRow{index: 0, end: 4 * time.Second, words: []stageListWord{{start: time.Second, end: 2 * time.Second}, {start: 3 * time.Second, end: 4 * time.Second}}}
	if got := stageListFrameDelay(row, 5*time.Second, 1500*time.Millisecond, true, false); got != time.Second/30 {
		t.Fatalf("active word delay %s", got)
	}
	if got := stageListFrameDelay(row, 5*time.Second, 2500*time.Millisecond, true, false); got != 500*time.Millisecond {
		t.Fatalf("word gap delay %s", got)
	}
	if got := stageListFrameDelay(row, 5*time.Second, 1500*time.Millisecond, false, false); got != 500*time.Millisecond {
		t.Fatalf("reduced motion delay %s", got)
	}
}

// 两种列表共用跳播契约；跳播不重排文字，也不能继续停在手动浏览位置。
func TestStageListSeekKeepsLayout(t *testing.T) {
	for _, style := range []string{"classic", "rush"} {
		t.Run(style, func(t *testing.T) {
			a := newTestApp()
			a.pl.Cue([]music.Track{{ID: "list-seek", Source: "fake", Duration: 60000}})
			lines := stageListTestLines()
			a.pl.Seek(lines[5].At)
			tt := ui.NewTester(func(c *ui.Context) {
				stageListTestView(c, a, stageFrame{style: style, lines: lines, pos: a.pl.Position(), motion: 1, seekRevision: a.pl.StageTempoRevision()})
			}, 700, 440)
			st := &a.stageList
			text := st.layout.rows[0].text
			for _, target := range []int{9, 3} {
				tt.Scroll(320, 230, 0, 110)
				if st.manual.IsZero() {
					t.Fatal("manual scroll was not captured")
				}
				a.pl.Seek(lines[target].At)
				tt.Frame()
				active := st.layout.active(stageFrame{style: style, current: target, pos: lines[target].At})
				if !st.manual.IsZero() || st.scroll.Y != st.layout.target(active) {
					t.Fatalf("seek left stale scroll %v", st.scroll.Y)
				}
				if st.layout.rows[0].text != text {
					t.Fatal("seek rebuilt unchanged text layout")
				}
			}
		})
	}
}
