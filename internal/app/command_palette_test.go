package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// ⌘K 打开命令面板，拼音能找到中文命令，Esc 关闭。
func TestCommandPalettePinyin(t *testing.T) {
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(i18n.English)
	a := newTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	st := &a.commandPalette
	if !ensureSignal(&st.open).Peek() {
		t.Fatal("Cmd+K did not open the palette")
	}
	if len(st.matches) == 0 {
		t.Fatal("the palette listed nothing")
	}
	tt.Type("shezhi")
	settled(tt)
	titles := make([]string, len(st.matches))
	for i, m := range st.matches {
		titles[i] = m.title
	}
	if len(st.matches) == 0 || st.matches[0].title != T("Settings…") {
		t.Fatalf("pinyin did not find Settings (query %q): %q", st.query, titles)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if ensureSignal(&st.open).Peek() {
		t.Fatal("Escape left the palette open")
	}
}

// 面板直接搜队列里的歌，回车跳到那一首。
func TestCommandPaletteFindsQueueSong(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "晴天"), song("2", "雨天")})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("yutian")
	settled(tt)
	st := &a.commandPalette
	at := -1
	for i, m := range st.matches {
		if m.title == "雨天" {
			at = i
		}
	}
	if at < 0 {
		t.Fatalf("pinyin did not find the queued song: %+v", st.matches)
	}
	st.at = at
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if ensureSignal(&st.open).Peek() {
		t.Fatal("Enter left the palette open")
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "2" {
		t.Fatalf("Enter played %v, want the queued song", cur)
	}
}
