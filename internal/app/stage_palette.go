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
	// v3：AI 为整首歌选的舞台配置。Locked 表示用户手动改过，
	// 之后不再自动覆盖这首歌。
	Style      string `json:"style,omitempty"`
	Background string `json:"background,omitempty"`
	Beats      string `json:"beats,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Locked     bool   `json:"locked,omitempty"`
}

type stageSong struct {
	key string
	// 无稳定来源身份时仅按本次播放项区分，绝不写入设置。
	entry uint64
	item  *music.Track
}
type stagePaletteJob struct{ useWhenReady bool }
type stagePaletteTask struct {
	song  stageSong
	track music.Track
}
type stagePaletteState struct {
	jobs         map[stageSong]*stagePaletteJob
	excerptFor   stageSong
	temporaryFor stageSong
	temporary    songStagePalette
	ink          stageInk
	lastColors   ai.StagePalette
	lastInk      stageInk
	// 自动配置：失败冷却是内存状态，重启清空；pending 串行处理，
	// 一次只发一个模型请求。
	failed   map[stageSong]time.Time
	pending  []stagePaletteTask
	autoFor  stageSong
	aheadFor stageSong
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
	// AI 为这首歌选过的配置：显示选择与理由，锁定后提供恢复入口。
	if exists && !entry.Cover {
		beats := T("Off")
		if entry.Beats == "on" {
			beats = T("On")
		}
		menu.Item(T("AI Stage")).Subtitle(T(stageStyleChoice(entry.Style).label) + " · " + stageBackgroundLabel(entry.Background) + " · " + beats).Disabled(true)
		if entry.Reason != "" {
			menu.Item(T("Reason")).Subtitle(entry.Reason).Disabled(true)
		}
	}
	if exists && !entry.Cover && entry.Locked {
		if menu.Item(T("Restore AI Choice")).Chosen() {
			entry.Locked, entry.Cover = false, false
			if err := a.storeStagePalette(song, entry); err != nil {
				a.toast = T("Colors applied for this session; could not save")
			} else {
				a.toast = T("AI choice restored")
			}
		}
	}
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
	label := T("Generate Stage")
	if exists {
		label = T("Regenerate Stage")
	}
	if job != nil {
		label = T("Generating…")
	}
	if menu.Item(label).Subtitle(T("Uses your configured model and may incur a charge")).Disabled(job != nil || strings.TrimSpace(tr.Name) == "").Chosen() {
		a.generateStageConfig(tr, false)
	}
}

// generateStageConfig 让模型为 tr 选样式、背景、节拍和配色。auto 为
// true 时是自动分析：不发送歌词摘录、不弹成功提示，失败静默并冷却。
func (a *app) generateStageConfig(tr *music.Track, auto bool) {
	song := a.stageSong(tr)
	if tr == nil || a.stagePalette.jobs[song] != nil || strings.TrimSpace(tr.Name) == "" {
		return
	}
	if !auto && tr != a.pl.Current() {
		return
	}
	title, artist := tr.Name, tr.ArtistNames()
	var excerpt string
	if !auto && a.stagePalette.excerptFor == song {
		lines, _ := a.pl.Lyrics()
		excerpt = stageExcerpt(lines)
		a.stagePalette.excerptFor = stageSong{} // 歌词授权只对这次生成有效。
	}
	// 只有真正播放的这首歌才联网查曲风；队列预分析用本地描述，
	// 避免为后 10 首各发一次搜索请求。
	cfg := a.aiConfig(tr == a.pl.Current())
	if a.stagePalette.jobs == nil {
		a.stagePalette.jobs = make(map[stageSong]*stagePaletteJob)
	}
	job := &stagePaletteJob{useWhenReady: true}
	a.stagePalette.jobs[song] = job
	if !auto {
		a.toast = T("Generating Colors…")
	}
	cover := ""
	if art := a.npArt; art != nil && !art.failed {
		cover = stageCSSColor(art.tint)
	}
	styles, backgrounds := stageChoices()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		config, err := ai.GenerateStageConfig(ctx, newAIClient(cfg), title, artist, excerpt, cover, styles, backgrounds)
		a.post(func() {
			if a.stagePalette.jobs[song] != job {
				return
			}
			delete(a.stagePalette.jobs, song)
			current := song == a.stageSong(a.pl.Current())
			if err != nil {
				// 自动分析失败只冷却，不打断正在听歌的用户。
				if auto {
					if a.stagePalette.failed == nil {
						a.stagePalette.failed = make(map[stageSong]time.Time)
					}
					a.stagePalette.failed[song] = time.Now().Add(10 * time.Minute)
				} else if current {
					a.toast = stagePaletteError(err)
				}
				a.processStageConfigQueue()
				return
			}
			// 节拍模型没下载时不能悄悄拉 133 MB；这一维留空，继续用用户
			// 手动设置，而不是把用户的节拍效果关掉。
			if config.Beats == "on" && !a.stageWeb.beats.ready.Load() {
				config.Beats = ""
			}
			saveErr := a.storeStagePalette(song, songStagePalette{
				Version: 3, Colors: config.Dark, Theme: &config.StageTheme,
				Style: config.Style, Background: config.Background, Beats: config.Beats,
				Reason: config.Reason, Cover: !job.useWhenReady,
			})
			if !auto && current {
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
			a.processStageConfigQueue()
		})
	}()
}

// updateStageAutoConfig 在播放开始时为当前曲排队，打开待播清单时
// 才预分析后 10 首，避免在后台浏览时扩大付费请求范围。
func (a *app) updateStageAutoConfig() {
	if !a.settings.StageAutoConfig || strings.TrimSpace(a.settings.AIBaseURL) == "" || strings.TrimSpace(a.settings.AIModel) == "" {
		return
	}
	tr := a.pl.Current()
	if tr == nil || !a.pl.Playing() {
		return
	}
	song := a.stageSong(tr)
	if song != a.stagePalette.autoFor {
		a.stagePalette.autoFor = song
		a.queueStageConfig(song, tr)
	}
	queueShown := a.queueOpen || a.nowPlaying && (a.npPane == paneQueue || a.npPane == paneWall)
	if !queueShown {
		a.stagePalette.aheadFor = stageSong{}
	} else if a.stagePalette.aheadFor != song {
		a.stagePalette.aheadFor = song
		a.queueStageAhead(10)
	}
	a.processStageConfigQueue()
}

// queueStageConfig 把还没结果的歌放进自动分析队列。
func (a *app) queueStageConfig(song stageSong, tr *music.Track) {
	if a.stageConfigReady(song) {
		return
	}
	for _, task := range a.stagePalette.pending {
		if task.song == song {
			return
		}
	}
	a.stagePalette.pending = append(a.stagePalette.pending, stagePaletteTask{song: song, track: *tr})
}

// stageConfigReady 说这首歌是否已有结果、正在分析或还在失败冷却里。
func (a *app) stageConfigReady(song stageSong) bool {
	if a.songStagePalette(song).valid() {
		return true
	}
	if a.stagePalette.jobs[song] != nil {
		return true
	}
	until, cooling := a.stagePalette.failed[song]
	return cooling && time.Now().Before(until)
}

// queueStageAhead 把当前曲之后最多 n 首还没结果、且有稳定身份的曲目
// 排进自动分析队列；没有稳定身份的歌不写入设置，也不预分析。
func (a *app) queueStageAhead(n int) {
	order, at := a.pl.PlayOrder()
	if at < 0 {
		return
	}
	queue := a.pl.Queue()
	// 上限按播放位置计算，跳过缓存时也不扩展到第 11 首及以后的歌曲。
	for _, idx := range order[at+1 : min(len(order), at+1+n)] {
		if idx < 0 || idx >= len(queue) {
			continue
		}
		item := &queue[idx]
		song := a.stageSong(item)
		if song.key == "" || a.stageConfigReady(song) {
			continue
		}
		a.queueStageConfig(song, item)
	}
}

// processStageConfigQueue 串行处理自动分析：一次只发一个请求，避免
// 服务商限流。
func (a *app) processStageConfigQueue() {
	// 开关关掉后不再发起自动请求，尚未处理的预分析直接丢弃。
	if !a.settings.StageAutoConfig {
		a.stagePalette.pending = nil
		return
	}
	if len(a.stagePalette.pending) == 0 || len(a.stagePalette.jobs) > 0 {
		return
	}
	task := a.stagePalette.pending[0]
	a.stagePalette.pending = a.stagePalette.pending[1:]
	a.generateStageConfig(&task.track, true)
}

func stagePaletteError(err error) string {
	var service *ai.HTTPError
	switch {
	case errors.Is(err, ai.ErrInvalidStageConfig):
		return T("AI returned an invalid stage. Your manual settings were kept.")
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

// stageStyleFor 取当前曲实际使用的样式：AI 为这首歌选过且未被手动
// 覆盖时用它的选择，否则用全局设置。
func (a *app) stageStyleFor(tr *music.Track) string {
	if entry := a.songStagePalette(a.stageSong(tr)); entry.valid() && !entry.Locked &&
		entry.Style != "" && stageStylePick(entry.Style) {
		return entry.Style
	}
	if a.settings.StageStyle == "" {
		return "classic"
	}
	return a.settings.StageStyle
}

// stageBackgroundFor 取当前曲实际使用的背景，回退到隐现。
func (a *app) stageBackgroundFor(tr *music.Track) string {
	if entry := a.songStagePalette(a.stageSong(tr)); entry.valid() && !entry.Locked &&
		entry.Background != "" && stageBackgroundPick(entry.Background) {
		return entry.Background
	}
	if a.settings.StageBackground == "" {
		return "latent"
	}
	return a.settings.StageBackground
}

// stageBeatsFor 取当前曲实际使用的节拍模式：AI 选过且模型就绪时
// 用它的选择，否则用全局设置。
func (a *app) stageBeatsFor(tr *music.Track) string {
	if entry := a.songStagePalette(a.stageSong(tr)); entry.valid() && !entry.Locked &&
		entry.Beats != "" && (entry.Beats != "on" || a.stageWeb.beats.ready.Load()) {
		return entry.Beats
	}
	return a.settings.StageBeatMode
}

// lockStageConfig 标记这首歌由用户手动控制：AI 结果保留，但之后不再
// 自动覆盖样式、背景和节拍。
func (a *app) lockStageConfig(song stageSong) {
	entry := a.songStagePalette(song)
	if !entry.valid() || entry.Locked {
		return
	}
	entry.Locked = true
	if err := a.storeStagePalette(song, entry); err != nil {
		a.toast = T("Colors applied for this session; could not save")
	}
}

func (e songStagePalette) valid() bool {
	switch e.Version {
	case 1:
		return e.Colors.Valid()
	case 2:
		return e.Theme.Valid()
	case 3:
		// 样式和背景允许缺省（只带配色的旧结果），但给了就必须在清单里。
		return e.Theme.Valid() && (e.Style == "" || stageStylePick(e.Style)) &&
			(e.Background == "" || stageBackgroundPick(e.Background))
	}
	return false
}

// stageStylePick 说 id 是不是清单里的样式；classic 是 Flow 的空 ID 别名。
func stageStylePick(id string) bool {
	for _, s := range stageStyles {
		if s.id == id || id == "classic" && s.id == "" {
			return true
		}
	}
	return false
}

// stageBackgroundPick 只接受内置背景；url 依赖用户自己的地址，不算模型可选。
func stageBackgroundPick(id string) bool {
	for _, b := range stageBackgrounds {
		if b.id == id && id != "url" {
			return true
		}
	}
	return false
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
