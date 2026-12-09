package app

import (
	"testing"
	"time"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// 打开导出面板时优先沿用上次导出的语言；没有记录才跟随当前律动设置。
func TestStageVideoLanguageDefault(t *testing.T) {
	a := newTestApp()
	track := stageVideoTestTrack()
	a.settings.StageLanguage = "translation"
	a.settings.StageVideoLanguage = ""
	a.openStageVideoExport(track)
	if a.stageVideoDraft.language != "translation" {
		t.Fatalf("language = %q, want the stage setting", a.stageVideoDraft.language)
	}
	a.settings.StageVideoLanguage = "bilingual"
	a.openStageVideoExport(track)
	if a.stageVideoDraft.language != "" {
		t.Fatalf("language = %q, want bilingual", a.stageVideoDraft.language)
	}
	a.settings.StageVideoLanguage = "original"
	a.openStageVideoExport(track)
	if a.stageVideoDraft.language != "original" {
		t.Fatalf("language = %q, want the last export", a.stageVideoDraft.language)
	}
}

// 导出歌词按选择整理：原文、译文或双语，不影响全局舞台设置。
func TestStageLyricsWithLanguage(t *testing.T) {
	a := newTestApp()
	track := music.Track{Source: "fake", ID: "language", Name: "语言测试"}
	source := []lyrics.Line{{Text: "原文", Translation: "译文", At: time.Second, End: 2 * time.Second}}
	check := func(language, text, translation string) {
		t.Helper()
		got := a.stageLyricsWith(&track, source, language)
		if len(got) == 0 {
			t.Fatalf("%q: no lines", language)
		}
		if got[0].Text != text || got[0].Translation != translation {
			t.Fatalf("%q: got %q / %q, want %q / %q", language, got[0].Text, got[0].Translation, text, translation)
		}
	}
	check("original", "原文", "")
	check("translation", "译文", "")
	check("", "原文", "译文")
}
