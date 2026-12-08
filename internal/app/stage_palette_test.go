package app

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/ai"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

var testStagePalette = ai.StagePalette{Background: "#152333", Primary: "#fff5da", Secondary: "#a4c3d4", Accent: "#f8ba62"}

// 同色、极亮和极暗返回都要在最亮的合成背景上可读，存盘失败仍能在本次会话使用。
func TestStagePaletteContrastAndWriteFailure(t *testing.T) {
	long := lyrics.Build("[00:01]"+strings.Repeat("夜", 400), "")
	if got := stageExcerpt(long); got != strings.Repeat("夜", 300) {
		t.Fatal("excerpt exceeded 300 characters")
	}
	if got := stageExcerpt(lyrics.Build(strings.Repeat("[00:01]夜\n", 12), "")); strings.Count(got, "\n") != 7 {
		t.Fatal("excerpt exceeded eight lines")
	}
	for _, s := range []string{"#ffffff", "#000000", "#808080", "#05cc8d"} {
		ink := readableStageInk(ai.StagePalette{Background: s, Primary: s, Secondary: s, Accent: s})
		for _, bg := range []ui.Color{ink.bg, ink.bg.Alpha(.90).Over(white), ink.bg.Alpha(.90).Over(ui.RGB(0, 0, 0))} {
			for _, fg := range []ui.Color{ink.primary, ink.secondary, ink.accent} {
				if (stageLuminance(fg)+.05)/(stageLuminance(bg)+.05) < 4.5 {
					t.Fatalf("unreadable %s: %+v on %+v", s, fg, bg)
				}
			}
		}
	}
	a := newTestApp()
	a.settings.path = t.TempDir()
	tr := song("1", "a")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	key := a.stageSong(a.pl.Current())
	if err := a.storeStagePalette(key, songStagePalette{Version: 1, Colors: testStagePalette}); err == nil || a.resolveStageInk(a.pl.Current(), white).bg.A == 0 {
		t.Fatal("write failure discarded usable session colors")
	}
	if stagePaletteError(context.DeadlineExceeded) != T("Color request timed out. Try again.") || stagePaletteError(&ai.HTTPError{StatusCode: 401}) != T("Check the API key in AI settings.") {
		t.Fatal("failed requests lost actionable feedback")
	}
}

// 随机开关对同一首歌给出固定结果：切走再切回来样式和背景不变；
// 手动改过的歌保持手动设置。
func TestStageRandomIsStablePerSong(t *testing.T) {
	a := newTestApp()
	tr := song("1", "a")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	a.settings.StageRandom = true
	style, bg := a.stageStyleFor(&tr), a.stageBackgroundFor(&tr)
	for i := 0; i < 10; i++ {
		if a.stageStyleFor(&tr) != style || a.stageBackgroundFor(&tr) != bg {
			t.Fatal("random choice changed between frames")
		}
	}
	if !stageStylePick(style) || !stageBackgroundPick(bg) || bg == "url" {
		t.Fatalf("random choice outside catalog: %q %q", style, bg)
	}
	key := a.stageSong(&tr)
	a.lockStageConfig(key)
	if !a.songStagePalette(key).Locked {
		t.Fatal("manual choice did not lock")
	}
	a.settings.StageStyle, a.settings.StageBackground = "still", "sora"
	if a.stageStyleFor(&tr) != "still" || a.stageBackgroundFor(&tr) != "sora" {
		t.Fatal("locked song did not use manual settings")
	}
}
