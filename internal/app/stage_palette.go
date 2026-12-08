package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/ai"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

type songStagePalette struct {
	Version int             `json:"version"`
	Colors  ai.StagePalette `json:"colors"`
	Theme   *ai.StageTheme  `json:"theme,omitempty"`
	Cover   bool            `json:"cover,omitempty"`
}

type stageSong struct {
	key string
	// 无稳定来源身份时仅按本次播放项区分，绝不写入设置。
	entry uint64
	item  *music.Track
}
type stagePaletteJob struct{ useWhenReady bool }
type stagePaletteState struct {
	jobs         map[stageSong]*stagePaletteJob
	excerptFor   stageSong
	temporaryFor stageSong
	temporary    songStagePalette
	ink          stageInk
	lastColors   ai.StagePalette
	lastInk      stageInk
}
type stageInk struct{ bg, primary, secondary, accent ui.Color }

func (a *app) stageSong(tr *music.Track) stageSong {
	if tr == nil {
		return stageSong{}
	}
	if key := a.lyricTimingKey(tr); key != "" {
		digest := sha256.Sum256([]byte(key))
		return stageSong{key: hex.EncodeToString(digest[:])}
	}
	if order, at := a.pl.PlayOrder(); tr == a.pl.Current() && at >= 0 && at < len(order) {
		return stageSong{entry: a.pl.QueueEntryID(order[at])}
	}
	return stageSong{item: tr}
}

func (a *app) songStagePalette(song stageSong) songStagePalette {
	if song.key != "" {
		return a.settings.SongStagePalettes[song.key]
	}
	if a.stagePalette.temporaryFor == song {
		return a.stagePalette.temporary
	}
	return songStagePalette{}
}

func (a *app) storeStagePalette(song stageSong, entry songStagePalette) error {
	if song.key == "" {
		if song == a.stageSong(a.pl.Current()) {
			a.stagePalette.temporaryFor, a.stagePalette.temporary = song, entry
		}
		return nil
	}
	if a.settings.SongStagePalettes == nil {
		a.settings.SongStagePalettes = make(map[string]songStagePalette)
	}
	a.settings.SongStagePalettes[song.key] = entry
	return a.settings.save()
}

func stageExcerpt(lines []lyrics.Line) string {
	var excerpt []rune
	count := 0
	for _, line := range lines {
		text := strings.TrimSpace(line.Text)
		if text == "" {
			continue
		}
		if count > 0 {
			excerpt = append(excerpt, '\n')
		}
		for _, ch := range text {
			if len(excerpt) >= 300 {
				break
			}
			excerpt = append(excerpt, ch)
		}
		count++
		if count >= 8 || len(excerpt) >= 300 {
			break
		}
	}
	return strings.TrimSpace(string(excerpt))
}

func (a *app) stagePaletteMenu(menu *ui.Menu) {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	song := a.stageSong(tr)
	entry := a.songStagePalette(song)
	job := a.stagePalette.jobs[song]
	exists := entry.valid()
	if menu.Item(T("Use Cover Colors")).Radio(!exists || entry.Cover).Chosen() {
		if job != nil {
			job.useWhenReady = false
		}
		if exists && !entry.Cover {
			entry.Cover = true
			if a.storeStagePalette(song, entry) != nil {
				a.toast = T("Colors applied for this session; could not save")
			}
		}
	}
	if exists && menu.Item(T("Use Saved Colors")).Radio(!entry.Cover).Chosen() {
		if job != nil {
			job.useWhenReady = true
		}
		entry.Cover = false
		if a.storeStagePalette(song, entry) != nil {
			a.toast = T("Colors applied for this session; could not save")
		}
	}
	menu.Separator()
	if strings.TrimSpace(a.settings.AIBaseURL) == "" || strings.TrimSpace(a.settings.AIModel) == "" {
		if menu.Item(T("Configure AI Connection")).Chosen() {
			a.settingsPage, a.settingsQuery = "ai", ""
			a.stagePanelOpen = false
			a.openSettings()
		}
		return
	}
	lines, _ := a.pl.Lyrics()
	include := a.stagePalette.excerptFor == song
	if menu.Item(T("Include Lyric Excerpt")).Subtitle(T("Up to 8 lines and 300 characters")).Checked(include).Disabled(job != nil || len(lines) == 0).Chosen() {
		a.stagePalette.excerptFor = song
		if include {
			a.stagePalette.excerptFor = stageSong{}
		}
	}
	label := T("Generate Song Colors")
	if exists {
		label = T("Regenerate Song Colors")
	}
	if job != nil {
		label = T("Generating Colors…")
	}
	if menu.Item(label).Subtitle(T("Uses your configured model and may incur a charge")).Disabled(job != nil || strings.TrimSpace(tr.Name) == "").Chosen() {
		a.generateStagePalette(tr)
	}
}

func (a *app) generateStagePalette(tr *music.Track) {
	song := a.stageSong(tr)
	if tr == nil || tr != a.pl.Current() || a.stagePalette.jobs[song] != nil || strings.TrimSpace(tr.Name) == "" {
		return
	}
	title, artist := tr.Name, tr.ArtistNames()
	var excerpt string
	if a.stagePalette.excerptFor == song {
		lines, _ := a.pl.Lyrics()
		excerpt = stageExcerpt(lines)
		a.stagePalette.excerptFor = stageSong{} // 歌词授权只对这次生成有效。
	}
	cfg := a.aiConfig(false)
	if a.stagePalette.jobs == nil {
		a.stagePalette.jobs = make(map[stageSong]*stagePaletteJob)
	}
	job := &stagePaletteJob{useWhenReady: true}
	a.stagePalette.jobs[song] = job
	a.toast = T("Generating Colors…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		colors, err := ai.GenerateStagePalette(ctx, newAIClient(cfg), title, artist, excerpt)
		a.post(func() {
			if a.stagePalette.jobs[song] != job {
				return
			}
			delete(a.stagePalette.jobs, song)
			current := song == a.stageSong(a.pl.Current())
			if err != nil {
				if current {
					a.toast = stagePaletteError(err)
				}
				return
			}
			saveErr := a.storeStagePalette(song, songStagePalette{Version: 2, Colors: colors.Dark, Theme: &colors, Cover: !job.useWhenReady})
			if current {
				switch {
				case saveErr != nil && !job.useWhenReady:
					a.toast = T("Song colors are available for this session only")
				case saveErr != nil:
					a.toast = T("Colors applied for this session; could not save")
				case !job.useWhenReady:
					a.toast = T("Song colors saved")
				default:
					a.toast = T("Song colors applied")
				}
			}
		})
	}()
}

func stagePaletteError(err error) string {
	var service *ai.HTTPError
	switch {
	case errors.Is(err, ai.ErrInvalidPalette):
		return T("Invalid palette from the model. Try generating again.")
	case errors.Is(err, context.DeadlineExceeded):
		return T("Color request timed out. Try again.")
	case errors.As(err, &service):
		switch service.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return T("Check the API key in AI settings.")
		case http.StatusTooManyRequests:
			return T("Model rate limit reached. Try again later.")
		}
	}
	return T("Could not reach the color service. Try again.")
}

func stageLuminance(c ui.Color) float64 {
	linear := func(b uint8) float64 {
		v := float64(b) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

func readableStageInk(colors ai.StagePalette) stageInk {
	bg := ui.Hex(colors.Background)
	// 原生舞台的按钮是浅色。适配模型给的亮底，同时给极亮视频透出的 10% 预留对比度。
	for stageLuminance(bg) > 0.075 {
		bg = bg.Mix(ui.RGB(0, 0, 0), 0.16)
	}
	worst := stageLuminance(bg.Alpha(0.90).Over(white))
	ink := func(s string) ui.Color {
		c := ui.Hex(s)
		for (stageLuminance(c)+0.05)/(worst+0.05) < 4.5 {
			c = c.Mix(white, 0.18)
		}
		return c
	}
	return stageInk{bg: bg, primary: ink(colors.Primary), secondary: ink(colors.Secondary), accent: ink(colors.Accent)}
}

func (a *app) resolveStageInk(tr *music.Track, accent ui.Color) stageInk {
	base := stageInk{primary: white, secondary: white.Alpha(0.72), accent: accent}
	if len(a.settings.SongStagePalettes) == 0 && a.stagePalette.temporary.Version == 0 {
		return base
	}
	entry := a.songStagePalette(a.stageSong(tr))
	if !entry.valid() || entry.Cover {
		return base
	}
	if entry.Colors != a.stagePalette.lastColors {
		a.stagePalette.lastColors = entry.Colors
		a.stagePalette.lastInk = readableStageInk(entry.Colors)
	}
	return a.stagePalette.lastInk
}

func (e songStagePalette) valid() bool {
	return e.Version == 1 && e.Colors.Valid() || e.Version == 2 && e.Theme.Valid()
}

func readableOn(bg, fg ui.Color) ui.Color {
	l := stageLuminance(bg)
	end := white
	if l > 0.179 {
		end = ui.RGB(0, 0, 0)
	}
	for {
		f := stageLuminance(fg)
		if (max(l, f)+0.05)/(min(l, f)+0.05) >= 4.5 {
			return fg
		}
		next := fg.Mix(end, 0.16)
		if next == fg {
			return end
		}
		fg = next
	}
}

func (a *app) webStageTheme(key stageWebKey, entry songStagePalette) map[string]any {
	p := entry.Colors
	if entry.Theme.Valid() {
		if key.light {
			p = entry.Theme.Light
		} else {
			p = entry.Theme.Dark
		}
	}
	if !p.Valid() || key.light && !entry.Theme.Valid() {
		tint := ui.Hex("#6377a2")
		if key.art != nil && !key.art.failed {
			tint = key.art.tint
		}
		if entry.Colors.Valid() {
			tint = ui.Hex(entry.Colors.Accent)
		}
		if key.light {
			p = ai.StagePalette{Background: stageCSSColor(tint.Mix(white, .89)), Primary: "#192432", Secondary: "#435469", Accent: stageCSSColor(tint)}
		} else {
			p = ai.StagePalette{Background: stageCSSColor(tint.Mix(ui.Hex("#080c16"), .86)), Primary: "#f0f1ef", Secondary: "#c6ceda", Accent: stageCSSColor(tint.Mix(ui.Hex("#ffdf98"), .55))}
		}
	}
	bg := ui.Hex(p.Background)
	ink := stageInk{bg: bg, primary: readableOn(bg, ui.Hex(p.Primary)), secondary: readableOn(bg, ui.Hex(p.Secondary)), accent: readableOn(bg, ui.Hex(p.Accent))}
	a.stagePalette.ink = ink
	intensity := "normal"
	switch key.intensity {
	case "gentle":
		intensity = "calm"
	case "lively":
		intensity = "chaotic"
	}
	t := map[string]any{"name": "Oh MyGo", "fontStyle": "serif", "animationIntensity": intensity, "backgroundColor": p.Background, "primaryColor": stageCSSColor(ink.primary), "secondaryColor": stageCSSColor(ink.secondary), "accentColor": stageCSSColor(ink.accent)}
	if entry.Theme.Valid() {
		words := make([]ai.StageWordColor, 0, len(entry.Theme.WordColors))
		for _, w := range entry.Theme.WordColors {
			w.Color = stageCSSColor(readableOn(bg, ui.Hex(w.Color)))
			words = append(words, w)
		}
		t["wordColors"], t["lyricsIcons"] = words, entry.Theme.Icons
	}
	return t
}
