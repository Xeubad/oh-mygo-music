package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// 普通 LRC 也要逐词点亮，但来源提供的打点不能被估时替代。
func TestRushEstimatedAndSourceTiming(t *testing.T) {
	lines := lyrics.Build("[00:01]山海", "")
	words, _ := makeStageListFlow(lines[0], ui.Font{Size: 28}, 300, 4, ui.TextShape{})
	if len(words) != 2 {
		t.Fatalf("estimated word count = %d, want 2", len(words))
	}
	if got := stageListFlowProgress(words[0], 1500*time.Millisecond); got <= 0 || got >= 1 || stageListFlowProgress(words[1], 1500*time.Millisecond) != 0 {
		t.Fatalf("first word progress = %v; the second should not light yet", got)
	}
	line := lyrics.Line{At: time.Second, End: 4 * time.Second, Text: "山海", WordsSource: true,
		Words: []lyrics.Word{{Text: "山海", Start: 2 * time.Second, End: 3 * time.Second}}}
	words, _ = makeStageListFlow(line, ui.Font{Size: 28}, 300, 4, ui.TextShape{})
	if len(words) != 1 || stageListFlowProgress(words[0], 1500*time.Millisecond) != 0 || stageListFlowProgress(words[0], 2500*time.Millisecond) != .5 {
		t.Fatalf("source timing was not preserved: %+v", words)
	}
}

// 扫光结束要画到边界，词间空隙则不必维持动画帧率。
func TestRushFrameDelayAtWordBoundaries(t *testing.T) {
	row := &stageListRow{end: 3 * time.Second, flow: []stageListFlowWord{{start: time.Second, end: 2 * time.Second}}}
	if got := stageListFrameDelay(row, 4*time.Second, 1990*time.Millisecond, true, false); got != 10*time.Millisecond {
		t.Fatalf("sweep end delay = %s, want 10ms", got)
	}
	if got := stageListFrameDelay(row, 4*time.Second, 2200*time.Millisecond, true, false); got <= time.Second/30 || got > 800*time.Millisecond {
		t.Fatalf("word gap delay = %s", got)
	}
	if got := stageListFrameDelay(row, 4*time.Second, 1500*time.Millisecond, false, true); got != 500*time.Millisecond {
		t.Fatalf("reduced motion delay = %s, want 500ms", got)
	}
}

// 从进度条或外部跳播时，浏览中的 Rush 列表也要立即对齐新句。
func TestRushSeekCancelsManualFollowHold(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{{ID: "rush-seek", Source: "fake", Duration: 60000}})
	lines := stageListTestLines()
	a.pl.Seek(lines[5].At)
	tt := ui.NewTester(func(c *ui.Context) {
		stageListTestView(c, a, stageFrame{style: "rush", lines: lines, pos: a.pl.Position(),
			motion: 1, seekRevision: a.pl.StageTempoRevision()})
	}, 700, 440)
	st := &a.stageList
	for _, target := range []int{9, 3} {
		start := st.scroll.Y
		tt.Scroll(320, 230, 0, 110)
		if st.scroll.Y <= start || st.manual.IsZero() {
			t.Fatal("scroll did not enter manual browsing")
		}
		a.pl.Seek(lines[target].At)
		tt.Frame()
		active := st.layout.active(stageFrame{style: "rush", current: target, pos: lines[target].At})
		if !st.manual.IsZero() || st.scroll.Y != st.layout.target(active) {
			t.Fatalf("seek to %d left the list behind: offset %v", target, st.scroll.Y)
		}
	}
}
