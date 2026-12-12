package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

type lyricDisplayCache struct {
	source  *lyrics.Line
	count   int
	key     string
	options lyrics.DisplayOptions
	shown   []lyrics.Line
}

var lyricScripts = []struct{ id, label string }{
	{"", N("Follow Interface")},
	{"simplified", N("Simplified Chinese")},
}

func (a *app) lyricKey(track *music.Track) string {
	source := track.Source
	if source == "" && a.library != nil {
		source = a.library.id
	}
	return source + "\x00" + track.ID
}

func (a *app) lyricOptions(track *music.Track, hideTranslation bool) lyrics.DisplayOptions {
	simplify := a.settings.LyricsScript == "simplified" || a.settings.LyricsScript == "" && i18n.Language() == i18n.Chinese
	return lyrics.DisplayOptions{Simplify: simplify, OriginalChinese: a.settings.ChineseLyrics[a.lyricKey(track)], HideTranslation: hideTranslation}
}

func (a *app) displayedLyrics(track *music.Track, source []lyrics.Line) []lyrics.Line {
	if len(source) == 0 {
		return source
	}
	options := a.lyricOptions(track, a.settings.HidePlaybackTranslation)
	cache := &a.lyricDisplay
	key := a.lyricKey(track)
	// 播放帧只复用结果；歌词数据或任一显示选择变化时才重新转换。
	if cache.source != &source[0] || cache.count != len(source) || cache.key != key || cache.options != options {
		*cache = lyricDisplayCache{source: &source[0], count: len(source), key: key, options: options, shown: lyrics.Display(source, options)}
	}
	return cache.shown
}

func hasTranslation(lines []lyrics.Line) bool {
	for _, line := range lines {
		if line.Translation != "" {
			return true
		}
	}
	return false
}

func (a *app) saveLyricChoices() {
	if err := a.settings.save(); err != nil {
		a.toast = T("Could not save display preferences")
	}
	a.requestShareRender()
	a.redraw()
}

func (a *app) lyricScriptItems(menu *ui.Menu, track *music.Track, changed func()) {
	save := func() {
		a.saveLyricChoices()
		if changed != nil {
			changed()
		}
	}
	for _, option := range lyricScripts {
		menu.Item(T(option.label)).Radio(a.settings.LyricsScript == option.id).OnClick(func() {
			a.settings.LyricsScript = option.id
			save()
		})
	}
	menu.Separator()
	key := a.lyricKey(track)
	menu.Item(T("Treat Lyrics as Chinese")).Checked(a.settings.ChineseLyrics[key]).OnClick(func() {
		if a.settings.ChineseLyrics == nil {
			a.settings.ChineseLyrics = make(map[string]bool)
		}
		if a.settings.ChineseLyrics[key] {
			delete(a.settings.ChineseLyrics, key)
		} else {
			a.settings.ChineseLyrics[key] = true
		}
		save()
	})
}

func (a *app) lyricDisplayButton(track *music.Track) {
	button := npGlassControl(ui.ButtonBase().Key("lyrics-display").Style(s.Padding(6, 12)).FocusRing(false).Label(T("Lyrics Display")).Tooltip(T("Lyrics Display")))
	button.Style(s.TextColor(white.Alpha(0.84)), s.Hover(s.TextColor(white)))
	button.Style(s.Pressed(s.Scale(0.97)), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}))
	button.Children(func() {
		ui.Text(T("Lyrics Display")).Style(s.FontSize(12), s.FontWeight(600))
	})
	button.Menu(func(menu *ui.Menu) {
		lines, _ := a.pl.Lyrics()
		available := hasTranslation(lines)
		item := menu.Item(T("Show Translation")).Checked(!a.settings.HidePlaybackTranslation).Disabled(!available)
		if !available {
			item.Subtitle(T("No translation available"))
		}
		item.OnClick(func() {
			a.settings.HidePlaybackTranslation = !a.settings.HidePlaybackTranslation
			a.saveLyricChoices()
		})
		menu.Separator()
		a.lyricScriptItems(menu, track, nil)
	})
}
