package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
)

func (a *app) renderRushStage(c *ui.Context, s stageFrame) {
	// 预览也从媒体时间判断当前句，不使用面板传入的示例索引。
	s.current = lyrics.Index(s.lines, s.pos)
	if s.w <= 0 || s.h <= 0 {
		return
	}
	if s.preview {
		drawStageListRushBackground(c, s)
	}
	width := min(s.w*0.84, 720)
	look := stageListLook{font: max(14, min(64, s.w*0.07, s.h*0.16)), anchor: 1.0 / 3.0, align: ui.Start,
		box: ui.Rect{X: max(s.w*0.075, (s.w-width)*0.34), W: width, H: s.h}}
	a.renderStageScroll(c, s, look)
}

// 已唱完的词在行内直接画亮，只有羽化边缘需要独立遮罩图层。
func drawRushSweep(c *ui.Context, words []stageListFlowWord, x, y, font float32, pos time.Duration, ink ui.Color) {
	for i, word := range words {
		if progress := stageListFlowProgress(word, pos); progress > 0 && progress < 1 {
			drawStageListFlowWord(c, i, word, x, y, ink, progress, font*(16.0/28.0))
		}
	}
}

// 刷新跟随实际可见动效；字与字之间的空隙不必持续重建视图。
func stageListFrameDelay(row *stageListRow, next time.Duration, pos time.Duration, animate, background bool) time.Duration {
	frame := time.Second / 30
	if animate && background {
		return frame
	}
	wait := time.Second
	active := false
	add := func(at time.Duration) {
		if at > pos {
			wait = min(wait, at-pos)
		}
	}
	add(next)
	if row != nil {
		add(row.end)
		active = row.index < 0 && pos >= row.at && pos < row.end
		// Classic 使用字形范围扫光，Rush 使用逐词盒子；共享同一唤醒边界。
		for _, w := range row.words {
			add(w.start)
			add(w.end)
			active = active || pos >= w.start && pos < w.end
		}
		for _, w := range row.flow {
			add(w.start)
			add(w.end)
			active = active || pos >= w.start && pos < w.end
		}
	}
	if animate && active {
		return min(frame, wait)
	}
	return wait
}
