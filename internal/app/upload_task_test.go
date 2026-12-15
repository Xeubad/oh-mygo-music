package app

import (
	"context"
	"strings"
	"testing"

	"mygo-music/internal/music"
	"mygo-music/internal/upload"
)

// 勾了投稿平台就先确认一次公开投递，取消则不导出也不上传。
func TestStageVideoExportAsksBeforePublicUpload(t *testing.T) {
	a := newTestApp()
	a.settings.UploadTargets = "bilibili"
	previousSave := saveStageVideoAs
	saveStageVideoAs = func(*app, string, string) (string, error) { return "", nil }
	t.Cleanup(func() { saveStageVideoAs = previousSave })

	d := stageVideoDraftForTest(a)
	d.targets = []string{"bilibili"}
	a.beginStageVideoExport(d)
	if a.uploadAsk == nil {
		t.Fatal("公开投稿前没有确认")
	}
	if len(a.backgroundTasks) != 0 || a.stageVideo != nil {
		t.Fatal("还没确认就开始导出了")
	}
}

// stageVideoDraftForTest 是面板上最普通的一次导出草稿。
func stageVideoDraftForTest(a *app) stageVideoDraft {
	return a.stageVideoDraftFor(song("1", "甲"), false)
}

// 导出完成后同一张任务卡接着显示上传，传完才结案。
func TestStageVideoUploadContinuesTheSameTask(t *testing.T) {
	a := newTestApp()
	previous := uploadFileFunc
	var got uploadAttempt
	uploadFileFunc = func(ctx context.Context, attempt uploadAttempt, progress upload.Progress) error {
		got = attempt
		return progress(upload.Verifying)
	}
	t.Cleanup(func() { uploadFileFunc = previous })

	job := &stageVideoJob{
		track:      song("1", "甲"),
		outputPath: "out.mp4",
		options:    stageVideoOptions{targets: []string{"bilibili"}},
	}
	job.task = a.newBackgroundTask("甲", "Stage video")
	job.task.status = T("Video exported")
	finished := 1.0
	job.task.progress = &finished
	ch := posts(a)
	a.updateStageVideoTask(job)
	if job.task.progress != nil || job.task.cancel == nil || job.task.state != backgroundTaskRunning {
		t.Fatal("录制的进度或取消按钮没有切换到投稿")
	}
	until(t, ch, func() bool { return job.task.state != backgroundTaskRunning })

	if job.task.state != backgroundTaskSucceeded {
		t.Fatalf("任务卡停在 %v", job.task.state)
	}
	if job.task.upload.results["bilibili"].State != uploadConfirmed || len(a.backgroundTasks) != 1 {
		t.Fatalf("结案状态没提到上传结果: %q", job.task.status)
	}
	if got.platform != "bilibili" || got.fields.title != "甲" {
		t.Fatalf("投稿字段没按平台给到: %+v", got)
	}
}

// 预设里的标题和简介用 {song}、{artist} 展开，标签按逗号拆开。
func TestUploadPresetFillsTheSongIntoThePost(t *testing.T) {
	a := newTestApp()
	a.settings.UploadPresets = map[string]*uploadPreset{
		"douyin": {Title: "{song}", Description: "{artist}《{song}》律动视频", Tags: "音乐, 律动，，音乐"},
	}

	fields := a.uploadFieldsFor("douyin", song("1", "甲"))

	if fields.title != "甲" {
		t.Fatalf("标题模板没展开: %q", fields.title)
	}
	if fields.description == "" || strings.Contains(fields.description, "{") {
		t.Fatalf("简介模板没展开: %q", fields.description)
	}
	if len(fields.tags) != 2 || fields.tags[0] != "音乐" || fields.tags[1] != "律动" {
		t.Fatalf("标签没拆对: %v", fields.tags)
	}
}

// 没写预设时仍用「歌手 - 歌名」，不因预设为空而投空标题。
func TestUploadPresetFallsBackToTheTrackTitle(t *testing.T) {
	a := newTestApp()
	fields := a.uploadFieldsFor("bilibili", song("1", "甲"))
	if fields.title != "甲" {
		t.Fatalf("默认标题不对: %q", fields.title)
	}
	if len(fields.tags) != 1 || fields.tags[0] != "音乐" || fields.description != "" {
		t.Fatalf("B 站缺少默认音乐标签: %+v", fields)
	}
	if other := a.uploadFieldsFor("douyin", song("1", "甲")); len(other.tags) != 0 {
		t.Fatalf("抖音不应补 B 站标签: %+v", other)
	}
}

// 默认抖音标题过长时保留完整歌名和署名，其他平台与用户模板独立。
func TestUploadDouyinDefaultTitle(t *testing.T) {
	a := newTestApp()
	tr := song("1", "Northern Lights")
	tr.Artists = []music.Artist{{Name: "River"}, {Name: "Summer Orchestra"}}
	full := "River, Summer Orchestra - Northern Lights"
	d := a.uploadFieldsFor("douyin", tr)
	if d.title != "River - Northern Lights" || d.description != full {
		t.Fatalf("lost the song or the full credits: %+v", d)
	}
	if b := a.uploadFieldsFor("bilibili", tr); b.title != full || b.description != "" {
		t.Fatalf("changed Bilibili: %+v", b)
	}
	a.uploadPreset("douyin").Description = "Live · {artist}"
	if f := a.uploadFieldsFor("douyin", tr); f.description != "Live · River, Summer Orchestra" {
		t.Fatalf("changed the description template: %q", f.description)
	}
	a.uploadPreset("douyin").Title = "{artist} / {song}"
	if f := a.uploadFieldsFor("douyin", tr); f.title != "River, Summer Orchestra / Northern Lights" {
		t.Fatalf("rewrote a custom title: %q", f.title)
	}
	tr.Name = strings.Repeat("歌", 30)
	if short := shortDouyinTitle(tr); short != tr.Name {
		t.Fatalf("did not keep the full song name: %q", short)
	}
	tr.Name += "🎵"
	if short := shortDouyinTitle(tr); short != "" {
		t.Fatalf("silently truncated the song name: %q", short)
	}
}
