package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

func stageVideoTestTrack() music.Track {
	return music.Track{Source: "fake", ID: "video-ui", Name: "导出一首", Artists: []music.Artist{{Name: "歌手"}}, Duration: 30000}
}

// 从曲目进入制作页后切换画幅，离开再从视频作品继续编辑仍能还原两版草稿。
func TestStageVideoEditorNavigation(t *testing.T) {
	a := newTestApp()
	a.openStageVideoExport(stageVideoTestTrack())
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	for _, label := range []string{T("Tall 9:16"), "720p", T("Use Frame as Cover"), T("View Projects"), T("Continue Editing")} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	}
	if len(a.videoWorks) != 1 || a.stageVideoDraft.portrait || a.stageVideoDraft.height != 1080 || a.videoWorks[0].Versions[1].Height != 720 || a.videoWorks[0].Versions[1].Cover != "frame" {
		t.Fatal("重新打开作品丢失了独立的画幅、画质或封面")
	}
}

// 点导出后选好保存位置，任务卡出现并且可以取消。
func TestStageVideoExportStartsTask(t *testing.T) {
	a := newTestApp()
	// 测试环境没有编码器：假定已就绪，别走下载确认。
	previousFind := findStageVideoFFmpeg
	findStageVideoFFmpeg = func(string) (string, bool) { return "ffmpeg", true }
	defer func() { findStageVideoFFmpeg = previousFind }()
	a.settings.StageStyle = "cadenza"
	a.settings.StageBackground = "latent"
	track := stageVideoTestTrack()
	output := filepath.Join(t.TempDir(), "out.mp4")
	previousSave := saveStageVideoAs
	saveStageVideoAs = func(*app, string, string) (string, error) { return output, nil }
	defer func() { saveStageVideoAs = previousSave }()
	var started stageVideoOptions
	previousStart := startStageVideoFunc
	startStageVideoFunc = func(a *app, tr music.Track, out string, options stageVideoOptions) (*stageVideoJob, error) {
		started = options
		return &stageVideoJob{track: tr, outputPath: out, options: options, status: T("Recording stage video…")}, nil
	}
	defer func() { startStageVideoFunc = previousStart }()

	a.openStageVideoExport(track)
	a.stageVideoDraft.language = "original"
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click(Tf("Export %s", videoShape(false))); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.stageVideoDraft.work.Versions[0].State != videoRunning {
		t.Fatal("作品没有进入导出中")
	}
	if len(a.backgroundTasks) != 1 {
		t.Fatalf("got %d background tasks, want 1", len(a.backgroundTasks))
	}
	task := a.backgroundTasks[0]
	if task.state != backgroundTaskRunning || task.cancel == nil {
		t.Fatalf("task state %v, cancel %v", task.state, task.cancel != nil)
	}
	if started.language != "original" {
		t.Fatalf("export language = %q, want original", started.language)
	}
	if a.settings.StageVideoLanguage != "original" {
		t.Fatalf("saved language = %q, want original", a.settings.StageVideoLanguage)
	}
}
