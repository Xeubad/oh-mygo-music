package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/ai"
	"mygo-music/internal/i18n"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
	"mygo-music/internal/stageweb"
)

const stageOrigin = "mygostage://localhost"

type stageWebCover struct {
	path string
	data []byte
}

type stageWebHost struct {
	beats                        stageBeatState
	token                        string
	session                      *mygo.Session
	view                         *mygo.WebView
	cancel                       context.CancelFunc
	out                          chan stageWebUpdate
	open, opening, ready, failed bool
	presented                    bool
	settingsOpen                 bool
	ink                          stageInk
	epoch, coverID               uint64
	instance                     uint64
	track                        *music.Track
	song                         stageSong
	playbackID                   uint64
	songSeed                     string
	last                         stageWebKey
	lines                        *lyrics.Line
	count                        int
	force                        bool
	pos                          time.Duration
	rate                         float64
	playing                      bool
	lastTick                     time.Time
	deadline                     *time.Timer
	cover                        atomic.Pointer[stageWebCover]
}

// 可比较的键让频段和播放位置更新时不必重新序列化整首歌词或封面。
type stageWebKey struct {
	beatMode                                            string
	modelsReady                                         bool
	style, bg, url, language, intensity, tuning, locale string
	bgTuning                                            string
	settingsOpen                                        bool
	theme                                               *ai.StageTheme
	colors                                              ai.StagePalette
	art                                                 *artwork
	reduced, light, loaded, controls                    bool
	duration                                            time.Duration
	title, artist, album                                string
}

type stageWebWord struct {
	Text  string  `json:"text"`
	Start float64 `json:"startTime"`
	End   float64 `json:"endTime"`
}
type stageWebLine struct {
	Romanization     string           `json:"romanization,omitempty"`
	BackgroundVocals []map[string]any `json:"backgroundVocals,omitempty"`
	Text             string           `json:"fullText"`
	Translation      string           `json:"translation,omitempty"`
	Start            float64          `json:"startTime"`
	End              float64          `json:"endTime"`
	Timed            bool             `json:"sourceWordTiming"`
	Words            []stageWebWord   `json:"words"`
	Chorus           bool             `json:"isChorus,omitempty"`
	Agent            string           `json:"agentId,omitempty"`
	Part             string           `json:"songPart,omitempty"`
}
type stageWebClock struct {
	Media   float64   `json:"media"`
	Mix     *float64  `json:"mix,omitempty"`
	Epoch   uint64    `json:"epoch"`
	Pos     float64   `json:"pos"`
	Rate    float64   `json:"rate"`
	Playing bool      `json:"playing"`
	Levels  []float32 `json:"levels,omitempty"`
}
type stageWebUpdate struct {
	scene map[string]any
	clock stageWebClock
}

func (a *app) registerStageProtocol() {
	a.initStageModels()
	assets, err := stageweb.Assets()
	if err != nil {
		a.stageWeb.failed = true
		return
	}
	var key [24]byte
	rand.Read(key[:])
	a.stageWeb.token = hex.EncodeToString(key[:])
	err = mygo.Protocol.HandleFunc("mygostage", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		switch {
		case strings.HasPrefix(r.URL.Path, "/analysis/"):
			a.serveStageAnalysis(w, r)
		case r.URL.Path == "/action/"+a.stageWeb.token && r.Method == http.MethodPost:
			var msg struct {
				Instance uint64
				Action   string
				Epoch    uint64
				Value    json.RawMessage
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&msg) != nil {
				http.Error(w, "invalid action", http.StatusBadRequest)
				return
			}
			a.post(func() {
				if msg.Instance == a.stageWeb.instance {
					a.stageWebAction(msg.Action, msg.Epoch, msg.Value)
				}
			})
			w.WriteHeader(http.StatusNoContent)
		case strings.HasPrefix(r.URL.Path, "/cover/"):
			cover := a.stageWeb.cover.Load()
			if cover == nil || r.URL.Path != cover.path {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(cover.data)
		case r.Method == http.MethodGet || r.Method == http.MethodHead:
			// zip.File 不能 Seek；按已知类型流式返回，兼容 Linux 的 MIME 校验。
			name := strings.TrimPrefix(r.URL.Path, "/")
			if !fs.ValidPath(name) {
				http.NotFound(w, r)
				return
			}
			f, err := assets.Open(name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer f.Close()
			switch {
			case strings.HasSuffix(name, ".js"):
				w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			case strings.HasSuffix(name, ".css"):
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
			case strings.HasSuffix(name, ".json"):
				w.Header().Set("Content-Type", "application/json")
			case strings.HasSuffix(name, ".html"):
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
			case strings.HasSuffix(name, ".woff2"):
				w.Header().Set("Content-Type", "font/woff2")
			case strings.HasSuffix(name, ".wasm"):
				w.Header().Set("Content-Type", "application/wasm")
			case strings.HasSuffix(name, ".svg"):
				w.Header().Set("Content-Type", "image/svg+xml")
			}
			if r.Method != http.MethodHead {
				_, _ = io.Copy(w, f)
			}
		default:
			http.NotFound(w, r)
		}
	})
	a.stageWeb.failed = err != nil
}

func (a *app) stageWebAction(action string, epoch uint64, value json.RawMessage) {
	s := &a.stageWeb
	if !s.open || s.view == nil {
		return
	}
	if action == "ready" {
		s.ready, s.force = true, true
		return
	}
	if action == "error" {
		if epoch != 0 && epoch != s.epoch {
			return
		}
		a.webStageFailure()
		return
	}
	if !s.ready || epoch != s.epoch || a.pl.Current() != s.track {
		return
	}
	switch action {
	case "seek":
		var seconds float64
		if json.Unmarshal(value, &seconds) == nil && seconds >= 0 && seconds <= a.pl.Duration().Seconds() {
			a.seekLyric(time.Duration(seconds * float64(time.Second)))
		}
	case "back":
		a.stageBack()
	case "fullscreen":
		a.toggleStageFullScreen()
	case "pointer":
		a.stageControls.wake, a.stageControls.keyboard = true, false
	case "toggle":
		a.pl.TogglePlay()
	case "events":
		a.saveStageEvents(epoch, value)
	case "analysis-unavailable":
		a.toast = T("Audio analysis unavailable for this track or device")
	case "settings-close":
		s.settingsOpen = false
	case "tuning":
		var patch struct {
			Target string
			Value  json.RawMessage
		}
		if !s.settingsOpen || len(value) > 32768 || json.Unmarshal(value, &patch) != nil || len(patch.Value) == 0 || patch.Value[0] != '{' {
			return
		}
		if patch.Target != s.last.style && patch.Target != "bg:"+s.last.bg {
			return
		}
		if a.settings.StageTunings == nil {
			a.settings.StageTunings = make(map[string]json.RawMessage)
		}
		a.settings.StageTunings[patch.Target] = patch.Value
		if a.settings.save() != nil {
			a.toast = T("Could not save display preferences")
		}
	}
}

func (a *app) webStageFailure() {
	a.leaveWebStage()
	a.stageWeb.failed = true
	a.toast = T("Full lyric stage unavailable. Using native lyrics.")
}

func (a *app) leaveWebStage() {
	s := &a.stageWeb
	s.open, s.opening, s.ready, s.presented = false, false, false, false
	s.settingsOpen = false
	s.ink = stageInk{}
	if s.deadline != nil {
		s.deadline.Stop()
		s.deadline = nil
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.view != nil {
		s.view.Destroy()
		s.view = nil
	}
	s.cover.Store(nil)
	s.instance++
	s.beats.audio.Store(nil)
	s.last = stageWebKey{}
	s.lines, s.track, s.out = nil, nil, nil
	s.epoch++
}

func (a *app) openWebStage() {
	s := &a.stageWeb
	s.opening, s.presented = false, false
	if !s.open || a.win == nil || !mygo.WebViewAvailable() {
		a.webStageFailure()
		return
	}
	if s.session == nil {
		s.session = mygo.NewSession("folia-stage")
	}
	view, err := a.win.NewWebView(mygo.WebViewOptions{
		URL: "about:blank", BackgroundColor: "#10141d",
		Page: mygo.PageOptions{Untrusted: true, Session: s.session},
	})
	if err != nil || view == nil {
		a.webStageFailure()
		return
	}
	s.view = view
	page := view.Page()
	page.SetPermissionHandler(func(mygo.PermissionRequest) bool { return false })
	page.SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		u, err := url.Parse(e.URL)
		if err != nil || !(u.Scheme == "mygostage" && u.Host == "localhost" || u.Scheme == "http" && u.Host == "mygostage.localhost") || u.Path != "/mygo/index.html" {
			e.PreventDefault()
		}
	})
	s.instance++
	if err := page.LoadURL(fmt.Sprintf("%s/mygo/index.html?obs=1&instance=%d#%s", stageOrigin, s.instance, s.token)); err != nil {
		a.webStageFailure()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.out = cancel, make(chan stageWebUpdate, 3)
	s.deadline = time.AfterFunc(20*time.Second, func() {
		a.post(func() {
			if s.view == view && !s.presented {
				a.webStageFailure()
			}
		})
	})
	go func(out <-chan stageWebUpdate) {
		// 这里等两帧才撤加载页：update 已执行只代表脚本收到场景，
		// 第二次 requestAnimationFrame 返回时浏览器已经实际呈现首帧。
		framed := false
		for {
			select {
			case <-ctx.Done():
				return
			case update := <-out:
				scene, serr := json.Marshal(update.scene)
				clock, cerr := json.Marshal(update.clock)
				if serr != nil || cerr != nil {
					continue
				}
				if _, err := page.EvalContext(ctx, "window.ohStage.update("+string(scene)+","+string(clock)+")"); err != nil && ctx.Err() == nil {
					a.post(func() {
						if s.view == view {
							a.webStageFailure()
						}
					})
					return
				}
				if !framed {
					// 隐藏窗口可能永远不触发绘制帧；超时只作兜底，可见窗口
					// 通常会在下一两次刷新后先完成两帧握手。
					if _, err := page.EvalContext(ctx, `new Promise(resolve => {
						let done = false;
						const finish = () => { if (!done) { done = true; resolve(true); } };
						requestAnimationFrame(() => requestAnimationFrame(finish));
						setTimeout(finish, 250);
					})`); err != nil {
						if ctx.Err() == nil {
							a.post(func() {
								if s.view == view {
									a.webStageFailure()
								}
							})
						}
						return
					}
					framed = true
					a.post(func() {
						if s.view != view || s.failed {
							return
						}
						s.presented = true
						if s.deadline != nil {
							s.deadline.Stop()
							s.deadline = nil
						}
					})
				}
			}
		}
	}(s.out)
}

func (a *app) webStageVisible() bool {
	return a.stageWeb.open && a.stageWeb.ready && a.npPane == paneStage
}

func webLines(source []lyrics.Line) []stageWebLine {
	out := make([]stageWebLine, len(source))
	for i, line := range source {
		l := stageWebLine{Text: line.Text, Translation: line.Translation, Start: line.At.Seconds(), End: line.End.Seconds(), Timed: line.WordsSource,
			Chorus: line.IsChorus, Agent: line.AgentID, Part: line.SongPart, Words: make([]stageWebWord, 0, len(line.Words))}
		for _, word := range line.Words {
			l.Words = append(l.Words, stageWebWord{word.Text, word.Start.Seconds(), word.End.Seconds()})
		}
		l.Romanization = line.Romanization
		for _, v := range line.BackgroundVocals {
			words := make([]stageWebWord, 0, len(v.Words))
			for _, word := range v.Words {
				words = append(words, stageWebWord{word.Text, float64(word.Start) / 1000, float64(word.End) / 1000})
			}
			l.BackgroundVocals = append(l.BackgroundVocals, map[string]any{"text": v.Text, "startTime": float64(v.Start) / 1000, "endTime": float64(v.End) / 1000, "agentId": v.AgentID, "translation": v.Translation, "words": words})
		}
		out[i] = l
	}
	return out
}

func stageCSSColor(c ui.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

func (a *app) mountWebStage(c *ui.Context, tr *music.Track) bool {
	s := &a.stageWeb
	if a.win == nil || s.failed || c.WindowHidden() || !a.nowPlaying {
		return false
	}
	if !s.open {
		s.open, s.opening = true, true
		a.win.Update(func() {
			if s.open && s.opening {
				a.openWebStage()
				a.redraw()
			}
		})
	}
	if s.view == nil {
		return false
	}
	// 画面铺到窗口四边，标题栏仅保留透明的原生拖动命中区。
	web := ui.WebView(c.Key("folia-stage"), s.view).Absolute().Top(0).Bottom(0).Left(0).Right(0)
	if !a.stageControls.fullScreen {
		ui.Box(c.Key("stage-top-drag")).Absolute().Top(0).Left(0).Right(0).Height(topBar(c)).DragWindow()
	}
	if !s.ready {
		return false
	}
	lines, loaded := a.pl.Lyrics()
	dim, _ := a.quietShown(c, web, tr, lines, loaded)
	quietUnder(web, dim)
	w, _ := c.Size()
	a.stageQuiet(c, dim, min(64, max(36, w*.045)), w)
	return true
}

func (a *app) updateWebStage(c *ui.Context, tr *music.Track, art *artwork) {
	s := &a.stageWeb
	song := a.stageSong(tr)
	playbackID := a.pl.StagePlaybackID()
	newSong := s.track != tr || s.song != song || playbackID != s.playbackID
	if newSong {
		s.epoch++
		s.songSeed = song.key
		if s.songSeed == "" {
			s.songSeed = tr.Name + "|" + tr.ArtistNames() + "|" + strconv.FormatUint(song.entry, 10)
		}
	}
	source, loaded := a.pl.Lyrics()
	lines := a.stageLyrics(tr, source)
	var first *lyrics.Line
	if len(lines) > 0 {
		first = &lines[0]
	}
	entry := a.songStagePalette(song)
	if entry.Cover || !entry.valid() {
		entry = songStagePalette{}
	}
	style := a.stageStyleFor(tr)
	key := stageWebKey{style: style, bg: a.stageBackgroundFor(tr), url: a.settings.StageBackgroundURL, language: a.settings.StageLanguage,
		intensity: a.settings.StageIntensity, tuning: string(a.settings.StageTunings[style]), locale: i18n.Language(),
		theme: entry.Theme, colors: entry.Colors, art: art, reduced: c.Preferences().ReduceMotion, light: !c.Theme().Dark, loaded: loaded, controls: a.stageControls.shown,
		duration: a.pl.Duration(), title: tr.Name, artist: tr.ArtistNames(), album: tr.Album.Name}
	if key.bg == "" {
		key.bg = "latent"
	}
	key.bgTuning = string(a.settings.StageTunings["bg:"+key.bg])
	key.settingsOpen = s.settingsOpen
	key.beatMode, key.modelsReady = a.stageBeatsFor(tr), s.beats.ready.Load()
	if newSong || key.beatMode != s.last.beatMode || key.modelsReady != s.last.modelsReady {
		a.setStageAnalysisTrack(tr, s.epoch)
	}
	pos, rate, playing := a.lyricPosition(), a.pl.Speed(), a.pl.Playing()
	now := time.Now()
	changed := newSong || s.force || key != s.last || first != s.lines || len(lines) != s.count
	if playing {
		c.After(100 * time.Millisecond)
	}
	if !changed && s.playing == playing && s.rate == rate && (pos == s.pos || playing && now.Sub(s.lastTick) < 75*time.Millisecond && math.Abs(float64(pos-s.pos)) < float64(160*time.Millisecond)) {
		return
	}
	update := stageWebUpdate{clock: stageWebClock{Epoch: s.epoch, Pos: pos.Seconds(), Rate: rate, Playing: playing}}
	update.clock.Media = a.pl.Position().Seconds()
	if progress, _, ok := a.pl.Mixing(); ok && style == "monet" {
		update.clock.Mix = &progress
	}
	if levels, ok := a.pl.StageLevelsAt(a.pl.Position()); ok {
		update.clock.Levels = levels[:]
	}
	if changed {
		if newSong || key.art != s.last.art {
			s.cover.Store(nil)
			if art != nil && len(art.stageJPEG) > 0 {
				s.coverID++
				s.cover.Store(&stageWebCover{"/cover/" + strconv.FormatUint(s.coverID, 10), art.stageJPEG})
			}
		}
		coverURL := ""
		if cv := s.cover.Load(); cv != nil {
			coverURL = cv.path
		}
		bg := key.bg
		if bg == "" {
			bg = "latent"
		}
		theme := a.webStageTheme(key, entry)
		s.ink = a.stagePalette.ink
		update.scene = map[string]any{"epoch": s.epoch, "seed": s.songSeed, "mode": style, "bg": bg, "url": key.url, "lang": key.locale, "cover": coverURL,
			"title": key.title, "artist": key.artist, "album": key.album, "duration": key.duration.Seconds(), "reduced": key.reduced, "theme": theme, "light": key.light,
			"subtitle": key.language == "", "fontScale": 1, "loading": !loaded, "controls": key.controls}
		if key.tuning != "" {
			update.scene["tuning"] = json.RawMessage(key.tuning)
		}
		update.scene["settings"] = key.settingsOpen
		update.scene["beatMode"], update.scene["modelsReady"], update.scene["analysisKey"] = key.beatMode, key.modelsReady, song.key
		if audio := s.beats.audio.Load(); audio != nil {
			update.scene["audio"] = audio.address
		}
		if key.bgTuning != "" {
			update.scene["bgTuning"] = json.RawMessage(key.bgTuning)
		}
		if newSong || s.force || first != s.lines || len(lines) != s.count {
			update.scene["lines"] = webLines(lines)
		}
	}
	select {
	case s.out <- update:
		s.force = false
		s.playbackID = playbackID
		s.last, s.pos, s.rate, s.playing, s.lastTick, s.lines, s.count, s.track, s.song = key, pos, rate, playing, now, first, len(lines), tr, song
	default:
		// 合并拥塞期间的时钟，下一次发送完整快照，暂停时也要补上最后一帧。
		s.force = true
		c.After(32 * time.Millisecond)
	}
}

var stageBackgrounds = []struct{ id, label string }{
	{"latent", N("Latent")}, {"common", N("Common")}, {"monet", N("Monet")}, {"nomand", N("Nomand")}, {"sora", N("Sora")}, {"url", N("Embedded webpage")},
}

func (a *app) stageBackgroundMenu(c *ui.Context, menu *ui.Menu) {
	bg := a.stageBackgroundFor(a.pl.Current())
	for _, item := range stageBackgrounds {
		if menu.Item(T(item.label)).Radio(bg == item.id).Disabled(item.id == "url" && a.settings.StageBackgroundURL == "").Chosen() {
			a.settings.StageBackground = item.id
			// 手动改背景即锁定这首歌：AI 结果保留，但不再自动覆盖。
			a.lockStageConfig(a.stageSong(a.pl.Current()))
			a.saveStageDisplay()
		}
	}
	if menu.Item(T("Use HTTPS address from clipboard")).Chosen() {
		raw := strings.TrimSpace(c.Services().ReadClipboard())
		u, err := url.Parse(raw)
		if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			a.toast = T("Copy an HTTPS webpage address first")
			return
		}
		a.settings.StageBackgroundURL, a.settings.StageBackground = raw, "url"
		a.saveStageDisplay()
	}
}
