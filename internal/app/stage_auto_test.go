package app

import (
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"mygo-music/internal/ai"
	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// AI 清单只含内置背景：classic 映射到 Flow 的空 ID，url 不交给模型。
func TestStageChoices(t *testing.T) {
	styles, backgrounds := stageChoices()
	if len(styles) != len(stageStyles) {
		t.Fatalf("styles %d, want %d", len(styles), len(stageStyles))
	}
	if styles[0].ID != "classic" || styles[0].Description == "" {
		t.Fatalf("classic choice %+v", styles[0])
	}
	for _, b := range backgrounds {
		if b.ID == "url" {
			t.Fatal("url background must not be offered to the model")
		}
	}
	if len(backgrounds) != len(stageBackgrounds)-1 {
		t.Fatalf("backgrounds %d, want %d", len(backgrounds), len(stageBackgrounds)-1)
	}
}

// Version 3 要求样式和背景在清单内；非法值整包不认。
func TestSongStagePaletteV3Validity(t *testing.T) {
	theme := ai.StageTheme{
		Dark:  ai.StagePalette{Background: "#152333", Primary: "#fff5da", Secondary: "#a4c3d4", Accent: "#f8ba62"},
		Light: ai.StagePalette{Background: "#faf9f5", Primary: "#212a36", Secondary: "#485061", Accent: "#315486"},
	}
	valid := songStagePalette{Version: 3, Theme: &theme, Style: "classic", Background: "latent"}
	if !valid.valid() {
		t.Fatal("valid v3 rejected")
	}
	for _, entry := range []songStagePalette{
		{Version: 3, Theme: &theme, Style: "missing", Background: "latent"},
		{Version: 3, Theme: &theme, Style: "classic", Background: "url"},
		{Version: 3, Style: "classic", Background: "latent"},
	} {
		if entry.valid() {
			t.Fatalf("invalid v3 accepted: %+v", entry)
		}
	}
}

// AI 选过且未锁定时以它的选择为准；手动改过（Locked）后回到全局设置。
func TestStageAIConfigResolution(t *testing.T) {
	a := newTestApp()
	tr := song("1", "AI Song")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	a.settings.StageStyle, a.settings.StageBackground, a.settings.StageBeatMode = "partita", "sora", "cached"
	theme := ai.StageTheme{
		Dark:  testStagePalette,
		Light: ai.StagePalette{Background: "#faf9f5", Primary: "#212a36", Secondary: "#485061", Accent: "#315486"},
	}
	songKey := a.stageSong(a.pl.Current())
	if err := a.storeStagePalette(songKey, songStagePalette{Version: 3, Theme: &theme, Style: "classic", Background: "latent", Beats: "off"}); err != nil {
		t.Fatal(err)
	}
	if got := a.stageStyleFor(a.pl.Current()); got != "classic" {
		t.Fatalf("style %q, want classic", got)
	}
	if got := a.stageBackgroundFor(a.pl.Current()); got != "latent" {
		t.Fatalf("background %q, want latent", got)
	}
	if got := a.stageBeatsFor(a.pl.Current()); got != "off" {
		t.Fatalf("beats %q, want off", got)
	}
	a.lockStageConfig(songKey)
	if got := a.stageStyleFor(a.pl.Current()); got != "partita" {
		t.Fatalf("locked style %q, want partita", got)
	}
	if got := a.stageBackgroundFor(a.pl.Current()); got != "sora" {
		t.Fatalf("locked background %q, want sora", got)
	}
	if got := a.stageBeatsFor(a.pl.Current()); got != "cached" {
		t.Fatalf("locked beats %q, want cached", got)
	}
}

// 已有结果、正在分析或失败冷却中的歌不会重复排队。
func TestStageConfigQueueSkipsReady(t *testing.T) {
	a := newTestApp()
	tr := song("1", "Queued")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	songKey := a.stageSong(a.pl.Current())
	theme := ai.StageTheme{
		Dark:  testStagePalette,
		Light: ai.StagePalette{Background: "#faf9f5", Primary: "#212a36", Secondary: "#485061", Accent: "#315486"},
	}
	if err := a.storeStagePalette(songKey, songStagePalette{Version: 3, Theme: &theme, Style: "classic", Background: "latent"}); err != nil {
		t.Fatal(err)
	}
	a.queueStageConfig(songKey, a.pl.Current())
	if len(a.stagePalette.pending) != 0 {
		t.Fatal("queued a song that already has a config")
	}
}

// 预分析只排当前曲之后的 10 首；失败冷却期内不再排队，冷却过期后恢复。
func TestStageConfigQueueAheadAndCooldown(t *testing.T) {
	a := newTestApp()
	tracks := make([]music.Track, 15)
	for i := range tracks {
		tracks[i] = song(strconv.Itoa(i), "Track")
		tracks[i].Source = "fake"
	}
	a.pl.Cue(tracks)
	a.queueStageAhead(10)
	if len(a.stagePalette.pending) != 10 {
		t.Fatalf("queued %d, want 10", len(a.stagePalette.pending))
	}
	first := a.stagePalette.pending[0].song
	a.stagePalette.jobs = map[stageSong]*stagePaletteJob{first: {}}
	a.stagePalette.pending = nil
	a.queueStageAhead(10)
	if len(a.stagePalette.pending) != 9 {
		t.Fatalf("skipping a pending request expanded the next-ten window to %d new songs", len(a.stagePalette.pending))
	}
	cooling := a.stageSong(a.pl.Current())
	a.stagePalette.failed = map[stageSong]time.Time{cooling: time.Now().Add(time.Minute)}
	a.queueStageConfig(cooling, a.pl.Current())
	for _, task := range a.stagePalette.pending {
		if task.song == cooling {
			t.Fatal("queued a song still cooling down")
		}
	}
	a.stagePalette.failed[cooling] = time.Now().Add(-time.Second)
	a.queueStageConfig(cooling, a.pl.Current())
	found := false
	for _, task := range a.stagePalette.pending {
		found = found || task.song == cooling
	}
	if !found {
		t.Fatal("expired cooldown still blocked the song")
	}
}

// 后 10 首只能在用户打开待播清单时排队，后台播放只处理当前曲。
func TestStageAutoConfigQueueVisibility(t *testing.T) {
	for _, pane := range []int{paneLyrics, paneQueue, paneWall} {
		t.Run(strconv.Itoa(pane), func(t *testing.T) {
			a := newTestApp()
			tracks := make([]music.Track, 15)
			for i := range tracks {
				tracks[i] = song(strconv.Itoa(i), "Track")
				tracks[i].Source = "fake"
			}
			a.pl.Cue(tracks)
			out := audio.NewPlayer(&silence{})
			out.SetVolume(0)
			out.Play()
			a.pl.Attach(out)
			defer out.Close()
			a.settings.StageAutoConfig = true
			a.settings.AIBaseURL, a.settings.AIModel = "http://127.0.0.1:1/v1", "fixture"
			current := a.stageSong(a.pl.Current())
			// 用正在进行的请求占位，验证排队边界，全程不发送模型请求。
			a.stagePalette.jobs = map[stageSong]*stagePaletteJob{current: {}}
			a.updateStageAutoConfig()
			if len(a.stagePalette.pending) != 0 {
				t.Fatal("background playback queued upcoming songs")
			}
			a.nowPlaying, a.npPane = true, pane
			a.queueOpen = pane == paneLyrics
			a.updateStageAutoConfig()
			a.updateStageAutoConfig()
			if got := len(a.stagePalette.pending); got != 10 {
				t.Fatalf("visible queue scheduled %d songs, want 10", got)
			}
		})
	}
}

// 在舞台面板里手动换样式会锁定这首歌，AI 选的样式不再覆盖手动值。
func TestStageManualStyleLocks(t *testing.T) {
	a := newTestApp()
	tr := song("1", "Locked")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	a.settings.StageStyle = "partita"
	theme := ai.StageTheme{
		Dark:  testStagePalette,
		Light: ai.StagePalette{Background: "#faf9f5", Primary: "#212a36", Secondary: "#485061", Accent: "#315486"},
	}
	key := a.stageSong(a.pl.Current())
	if err := a.storeStagePalette(key, songStagePalette{Version: 3, Theme: &theme, Style: "classic", Background: "latent"}); err != nil {
		t.Fatal(err)
	}
	a.nowPlaying, a.npPane = true, paneStage
	tt := ui.NewTester(a.view, 900, 640)
	tt.Move(450, 320)
	settled(tt)
	if err := tt.Click("Stage Style"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(T("Steps")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.songStagePalette(key).Locked || a.stageStyleFor(a.pl.Current()) != "partita" {
		t.Fatalf("manual style did not lock: %+v", a.songStagePalette(key))
	}
}

// 总开关关闭时，即使配好 AI 连接也不为播放排队。
func TestStageAutoConfigSwitchOff(t *testing.T) {
	a := newTestApp()
	a.settings.AIBaseURL, a.settings.AIModel = "http://127.0.0.1:1/v1", "fixture"
	a.pl.Cue([]music.Track{song("1", "Off")})
	a.updateStageAutoConfig()
	if len(a.stagePalette.pending) != 0 || a.stagePalette.autoFor != (stageSong{}) {
		t.Fatal("queued analysis while the switch was off")
	}
}

// 设置 MM_FRAMES 后，保存带 AI 自动配置开关的舞台面板。
func TestStageAutoPanelFrame(t *testing.T) {
	dir := framesDir(t)
	previous := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(previous) })
	a := newTestApp()
	a.settings.AIBaseURL, a.settings.AIModel = "https://example.com/v1", "fixture"
	a.settings.StageAutoConfig = true
	tr := song("1", "Frame")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	a.nowPlaying, a.npPane = true, paneStage
	tt := ui.NewTester(a.view, 900, 640)
	tt.Move(450, 320)
	settled(tt)
	if err := tt.Click(T("Stage Style")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	saveFrame(t, dir, "stage-ai-panel.png", tt.Image())
}
