package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 播放页的音色抽屉只在音源声明了 tone 设置时出现，选中即持久化。
func TestToneDrawerSavesVoice(t *testing.T) {
	a := newTestApp()
	posts(a)
	src := fake(a)
	src.vals["tone"] = "0"
	src.info.Settings = []music.Setting{{
		Key:   "tone",
		Type:  "select",
		Label: "音色",
		Options: []music.SettingOption{
			{Value: "0", Label: "真人发音"},
			{Value: "4", Label: "成熟大叔"},
		},
	}}
	saved := make(chan string, 4)
	src.setSetting = func(key, value string) error {
		saved <- key + "=" + value
		return nil
	}
	a.pl.Cue([]music.Track{song("2", "二")})
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("音色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("成熟大叔"); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, saved, "the tone saved"); got != "tone=4" {
		t.Fatalf("saved %q", got)
	}
}
