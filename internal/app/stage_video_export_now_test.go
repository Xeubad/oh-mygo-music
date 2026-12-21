package app

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"mygo-music/internal/music"
)

// 直接导出不打开面板，用当前舞台的样式、强度、语言和参数。
func TestStageVideoExportNow(t *testing.T) {
	a := newTestApp()
	a.settings.UploadSkipPublicConfirm = true
	a.settings.UploadTargets = "bilibili,douyin"
	a.settings.UploadSignedIn = map[string]bool{"bilibili": true}
	a.settings.StageStyle = "cadenza"
	a.settings.StageIntensity = "standard"
	a.settings.StageLanguage = "translation"
	track := song("1", "甲")
	a.pl.Cue([]music.Track{track})
	a.pl.Jump(0)
	language := "original"
	a.stagePanelOpen.Set(true)
	a.beginStageTrial(a.pl.Current())
	a.stageTrial.look = stageLook{Style: "cadenza", Background: "common", Intensity: "gentle", Language: language, FontScale: .84}
	a.changeStageTrial()

	previousFind := findStageVideoFFmpeg
	findStageVideoFFmpeg = func(string) (string, bool) { return "ffmpeg", true }
	defer func() { findStageVideoFFmpeg = previousFind }()
	previousSave := saveStageVideoAs
	saveStageVideoAs = func(*app, string, string) (string, error) { return "out.mp4", nil }
	defer func() { saveStageVideoAs = previousSave }()
	var got stageVideoOptions
	previousStart := startStageVideoFunc
	startStageVideoFunc = func(a *app, tr music.Track, out string, options stageVideoOptions) (*stageVideoJob, error) {
		got = options
		return &stageVideoJob{track: tr, options: options, status: "…"}, nil
	}
	defer func() { startStageVideoFunc = previousStart }()

	a.exportStageVideoNow()
	if a.route.page == pageVideoEditor || len(got.targets) > 0 || len(got.posts) > 0 || a.uploadAsk != nil {
		t.Fatal("the export panel opened for a direct export")
	}
	if len(a.backgroundTasks) != 1 {
		t.Fatalf("got %d background tasks, want 1", len(a.backgroundTasks))
	}
	if got.style != "cadenza" || got.bg != "common" || got.intensity != "gentle" || got.language != "original" || got.snapshot.FontScale != .84 {
		t.Fatalf("direct export used %+v", got)
	}
}

// 导出的外观在启动时固定，之后改设置不影响这次导出。
func TestStageVideoLookIsSnapshot(t *testing.T) {
	a := newTestApp()
	a.settings.StageTunings = map[string]json.RawMessage{"cadenza": json.RawMessage(`{"camera":1}`)}
	a.settings.StageBackgroundURL = "https://example.test/bg"
	look := a.stageVideoLookFor(song("1", "甲"), stageVideoOptions{style: "cadenza", bg: "url", language: "original"})
	if look.Tuning != `{"camera":1}` || look.url != "https://example.test/bg" || look.FontScale != 1 {
		t.Fatalf("look %+v", look)
	}
	a.settings.StageTunings["cadenza"] = json.RawMessage(`{"camera":2}`)
	a.settings.StageBackgroundURL = "https://example.test/other"
	if look.Tuning != `{"camera":1}` || look.url != "https://example.test/bg" {
		t.Fatal("the look followed a later change instead of its snapshot")
	}
}

// 导出面板曾在确认路径后重读设置，试用结束或换歌会丢失录音对应的临时参数。
func TestStageVideoTrialSnapshotSurvivesTrackChangeAndRetry(t *testing.T) {
	a, _ := stagePreviewSong()
	a.settings.StageVideoLanguage = "translation"
	a.pl.SetStream(&music.Stream{PlaybackID: "live"})
	a.stagePanelOpen.Set(true)
	a.beginStageTrial(a.pl.Current())
	a.stageTrial.look = stageLook{Style: "fume", Background: "common", Language: "original", Intensity: "standard", FontScale: 1.18}
	a.changeStageTrial()
	a.saveStageTuning("fume", json.RawMessage(`{"cameraSpeed":1.2}`))
	a.saveStageTuning("bg:common", json.RawMessage(`{"opacity":0.5}`))
	d := a.stageVideoDraftFor(*a.pl.Current(), false)
	seed := a.stageSong(a.pl.Current()).key
	a.videoWorkPath = filepath.Join(t.TempDir(), "video-works.json")
	a.newVideoWork(d)
	a.videoWorks = nil
	a.restoreVideoWorks(a.videoWorkPath)
	if len(a.videoWorks) != 1 {
		t.Fatal("trial video project was not restored")
	}
	work := a.videoWorks[0]
	a.stagePanelOpen.Set(false)
	a.pl.Cue([]music.Track{song("next", "乙")})
	for _, draft := range []stageVideoDraft{d, work.draft(false), work.draft(true), retryStageVideoDraft(&stageVideoJob{track: d.track, options: stageVideoOptionsOf(d)})} {
		look := a.stageVideoLookFor(draft.track, stageVideoOptionsOf(draft))
		if look.Seed != seed || look.Style != "fume" || look.Background != "common" || look.intensity != "standard" || look.language != "original" || look.FontScale != 1.18 || look.Tuning != `{"cameraSpeed":1.2}` || look.BackgroundTuning != `{"opacity":0.5}` {
			t.Fatalf("export lost the trial snapshot: %+v", look)
		}
	}
}
