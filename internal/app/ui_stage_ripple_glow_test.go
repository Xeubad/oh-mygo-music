package app

import (
	"testing"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// 预热把下一句每个字的辉光档位提前建好，换句那一帧就不用现场塑形。
func TestRippleGlowPrefetch(t *testing.T) {
	lines := lyrics.FromSource(&music.Lyrics{Lines: []music.LyricLine{
		{Start: 0, End: 2600, Text: "晚风越过山丘"},
		{Start: 2700, End: 5300, Text: "跟着星光继续唱"},
	}})
	s := stageFrame{style: "ripple", lines: lines, current: 0, pos: 0, w: 960, h: 556, motion: 1}
	cache := &colorStageCache{w: s.w, h: s.h, style: "ripple", lang: "zh"}
	pal := ripplePaletteOf(white)
	d := colorStagePaint{s: s, em: 63.4, cache: cache}
	next := cache.layout(&s.lines[1], d.em)
	if next == nil || len(next.pieces) == 0 {
		t.Fatal("下一句应当有排版")
	}
	if next.pieces[0].glow != nil {
		t.Fatal("预热前不该有辉光缓存")
	}
	// 每帧只建一个字，跑满这一句的块数就都该备齐。
	for range len(next.pieces) {
		d.prefetchGlow(pal)
	}
	if cache.glowNext != len(next.pieces) {
		t.Fatalf("预热进度 %d，应为 %d", cache.glowNext, len(next.pieces))
	}
	for i, p := range next.pieces {
		if p.glow == nil {
			t.Fatalf("第 %d 个字没有预热到辉光", i)
		}
		if len(p.glow.layouts) == 0 {
			t.Fatalf("第 %d 个字的辉光档位是空的", i)
		}
	}
	// 再跑不会越界，也不该把进度推过块数。
	d.prefetchGlow(pal)
	if cache.glowNext != len(next.pieces) {
		t.Fatalf("预热进度溢出到 %d", cache.glowNext)
	}
}

// 换成另一句时预热进度要重置，否则新的一句不会建。
func TestRippleGlowPrefetchResetsOnLine(t *testing.T) {
	lines := lyrics.FromSource(&music.Lyrics{Lines: []music.LyricLine{
		{Start: 0, End: 2000, Text: "第一句"},
		{Start: 2000, End: 4000, Text: "第二句"},
		{Start: 4000, End: 6000, Text: "第三句"},
	}})
	cache := &colorStageCache{w: 960, h: 556, style: "ripple", lang: "zh"}
	pal := ripplePaletteOf(white)
	d := colorStagePaint{s: stageFrame{style: "ripple", lines: lines, current: 0, w: 960, h: 556, motion: 1},
		em: 63.4, cache: cache}
	d.prefetchGlow(pal)
	if cache.glowLine != &lines[1] || cache.glowNext != 1 {
		t.Fatalf("应为第二句预热 1 个，得到 %v/%d", cache.glowLine.Text, cache.glowNext)
	}
	d.s.current = 1
	d.prefetchGlow(pal)
	if cache.glowLine != &lines[2] || cache.glowNext != 1 {
		t.Fatalf("换句后应重置为第三句，得到 %v/%d", cache.glowLine.Text, cache.glowNext)
	}
}
