package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/lyrics"
)

// 下一句的水印和各字柔光排版要在换句之前备好，每帧最多准备一份。
func TestRippleGlowPrefetch(t *testing.T) {
	lines := []lyrics.Line{{Text: "第一句"}, {At: time.Second, Text: "第二句"}, {At: 2 * time.Second, Text: "第三句"}}
	cache := &colorStageCache{w: 960, h: 556, style: "ripple", lang: "zh"}
	d := colorStagePaint{s: stageFrame{style: "ripple", lines: lines, w: cache.w, h: cache.h, motion: 1}, em: 63.4, cache: cache}
	build := false
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Size(10, 10).Draw(func(p *ui.Painter, _ ui.Rect) {
			if build {
				d.p = p
				d.prefetchGlow()
			}
		})
	}, 10, 10)
	build = true
	for current := range 2 {
		d.s.current = current
		l := cache.layout(&lines[current+1], d.em)
		tt.Frame()
		if l.watermark == nil || l.pieces[0].waveGlow != nil {
			t.Fatal("首帧应该只准备水印")
		}
		for i := range l.pieces {
			tt.Frame()
			if l.pieces[i].waveGlow == nil || i+1 < len(l.pieces) && l.pieces[i+1].waveGlow != nil {
				t.Fatalf("预热没有停在第 %d 个字", i+1)
			}
		}
	}
}
