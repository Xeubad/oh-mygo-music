package app

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
	"mygo-music/internal/upload"
)

// 旧版记住的平台和免确认设置不能让制作页在本地导出后自动投稿。
func TestUploadConfirmExportOnly(t *testing.T) {
	a := newTestApp()
	previousSave, previousStart, previousFind := saveStageVideoAs, startStageVideoFunc, findStageVideoFFmpeg
	t.Cleanup(func() {
		saveStageVideoAs, startStageVideoFunc, findStageVideoFFmpeg = previousSave, previousStart, previousFind
	})
	saveStageVideoAs = func(*app, string, string) (string, error) { return filepath.Join(t.TempDir(), "out.mp4"), nil }
	findStageVideoFFmpeg = func(string) (string, bool) { return "ffmpeg", true }
	var started stageVideoOptions
	startStageVideoFunc = func(a *app, tr music.Track, path string, options stageVideoOptions) (*stageVideoJob, error) {
		started = options
		return &stageVideoJob{track: tr, outputPath: path, options: options, recordDone: make(chan struct{})}, nil
	}
	a.settings.UploadTargets = "bilibili,douyin"
	a.settings.UploadSkipPublicConfirm = true
	a.openStageVideoExport(stageVideoTestTrack())
	tt := ui.NewTester(a.view, 960, 680)
	settled(tt)
	if err := tt.Click(Tf("Export %s", videoShape(false))); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	a.finishStageVideoRecording(a.stageVideo, nil)
	if a.uploadAsk != nil || len(a.backgroundTasks) != 1 || len(started.targets) != 0 || len(started.posts) != 0 || len(a.uploadQueue) != 0 || len(a.backgroundTasks[0].upload.results) != 0 {
		t.Fatal("本地导出继承了公开投稿目标")
	}
}

// 完成卡可独立补投一个平台，取消确认不上传，重新打开不带入上次取消的选择。
func TestUploadFromSavedCard(t *testing.T) {
	a := newTestApp()
	u := uploadForTest(t, a, "Northern Lights")
	u.task.update(u.task.generation, backgroundTaskSucceeded, "saved")
	a.settings.UploadTargets = "none"
	a.settings.UploadSkipPublicConfirm = true
	a.settings.UploadShowWindow = true
	a.uploadPreset("douyin").Description = "{song}\nLive"
	ch := posts(a)
	var got []uploadAttempt
	fakeUpload(t, func(ctx context.Context, attempt uploadAttempt, _ upload.Progress) error {
		got = append(got, attempt)
		return nil
	})
	tt := ui.NewTester(a.view, 960, 680)
	settled(tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	}
	click(T("Upload"))
	click(T(platformName("bilibili")))
	if a.uploadAsk == nil || !slices.Equal(a.uploadAsk.targets, []string{"bilibili"}) {
		t.Fatal("did not select the platform")
	}
	click(T("Cancel"))
	if a.uploadAsk != nil || len(a.uploadQueue) != 0 || len(u.results) != 0 {
		t.Fatal("canceled upload started")
	}
	click(T("Upload"))
	if len(a.uploadAsk.targets) != 0 {
		t.Fatal("reused canceled selection")
	}
	click(T(platformName("douyin")))
	click(T("Publish publicly"))
	until(t, ch, func() bool { return len(a.uploadQueue) == 0 })
	if len(got) != 1 || got[0].platform != "douyin" || !got[0].show || got[0].fields.description != "Northern Lights\nLive" || u.task.state != backgroundTaskSucceeded || a.settings.UploadTargets != "none" {
		t.Fatal("manual upload used the wrong platform, settings or text")
	}
}

// 核对结果只能修改原平台的状态，未找到稿件时也必须由用户再次确认才能投稿。
func TestUploadReviewDoesNotSubmit(t *testing.T) {
	for _, found := range []bool{false, true} {
		a := newTestApp()
		u := uploadForTest(t, a, "Paper Boats")
		u.results["bilibili"] = &uploadResult{State: uploadUncertain, Step: upload.Verifying}
		u.results["douyin"] = &uploadResult{State: uploadConfirmed}
		a.setUploadOutcome(u)
		tt := ui.NewTester(a.view, 900, 650)
		settled(tt)
		if err := tt.Click(Tf("Review %s submission", T(platformName("bilibili")))); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		choice := T("Confirmed not submitted")
		if found {
			choice = T("I found the post")
		}
		if err := tt.Click(choice); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if a.uploadAsk != nil || len(a.uploadQueue) != 0 || u.canUpload() == found || (u.task.state == backgroundTaskSucceeded) != found || u.results["douyin"].State != uploadConfirmed {
			t.Fatal("review lost another result or started a submission")
		}
		if !found {
			if err := tt.Click(T("Retry upload")); err != nil {
				t.Fatal(err)
			}
			if a.uploadAsk == nil || !slices.Equal(a.uploadAsk.targets, []string{"bilibili"}) {
				t.Fatal("retry was not scoped to the unsubmitted platform")
			}
		}
	}
}

// 打开创作者中心处理后，任务卡不该再用同一句「请先处理未提交的视频」催一遍。
func TestUploadPendingHandledText(t *testing.T) {
	r := &uploadResult{State: uploadFailed, problem: upload.ErrPendingVideos}
	pending := uploadResultText(r)
	r.handled = true
	if got := uploadResultText(r); got == pending {
		t.Fatal("still asking for the same pending videos")
	}
	// 其他失败原因不受影响，仍显示各自的处理办法。
	other := &uploadResult{State: uploadFailed, problem: upload.FormDescription, handled: true}
	if got, want := uploadResultText(other), uploadProblem(upload.FormDescription, ""); got != want {
		t.Fatalf("handled changed another failure: %q", got)
	}
}

// 旧版确认未提交后只保存失败状态和标题，后来找到稿件也应能补记回执，不能再次上传。
func TestUploadReviewAfterMissingPost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "works.json")
	a := newTestApp()
	a.restoreVideoWorks(path)
	a.openStageVideoExport(stageVideoTestTrack())
	w := a.stageVideoDraft.work
	videoTestFile(t, w, true)
	w.Results["bilibili"] = &uploadResult{State: uploadConfirmed}
	w.Results["douyin"] = &uploadResult{State: uploadFailed, Title: "Live"}
	if !a.saveVideoWorks() {
		t.Fatal("could not save the previous review")
	}

	b := newTestApp()
	b.restoreVideoWorks(path)
	b.settings.UploadSignedIn = map[string]bool{"douyin": true}
	w = b.videoWorks[0]
	b.open(route{page: pageVideoWorks})
	tt := ui.NewTester(b.view, 880, 580)
	settled(tt)
	for _, action := range []string{"Check submission", "Confirmed not submitted", "Check submission", "I found the post"} {
		if err := tt.Click(T(action)); err != nil {
			t.Fatal(err)
		}
		settled(tt)
		if len(b.uploadQueue) != 0 || w.Results["bilibili"].State != uploadConfirmed {
			t.Fatal("review started an upload or changed another platform")
		}
	}
	if b.uploadAsk != nil || w.Results["douyin"].State != uploadConfirmed || len(b.backgroundTasks) != 1 || b.backgroundTasks[0].upload.canUpload() {
		t.Fatal("the matched post can still be retried")
	}
	c := newTestApp()
	c.restoreVideoWorks(path)
	c.settings.UploadSignedIn = b.settings.UploadSignedIn
	w = c.videoWorks[0]
	c.confirmVideoWorkUpload(w, uploadPlatforms[1])
	if c.uploadAsk != nil || w.Results["douyin"].State != uploadConfirmed || w.Results["bilibili"].State != uploadConfirmed {
		t.Fatal("restart lost a submission or allowed a duplicate")
	}
}

// 从任务卡编辑投稿应打开原作品的失败平台，其他平台的核对状态和全局投稿模板保持不变。
func TestUploadEditFailedPost(t *testing.T) {
	a := newTestApp()
	a.openStageVideoExport(stageVideoTestTrack())
	w := a.stageVideoDraft.work
	videoTestFile(t, w, false)
	a.open(route{page: pageVideoWorks})
	w.Results["bilibili"] = &uploadResult{State: uploadUncertain}
	u := a.attachVideoUpload(a.newBackgroundTask(w.Track.Name, T("Stage video")), w.Track, w.Versions[0].Output, nil)
	u.work = w
	u.results["douyin"] = &uploadResult{State: uploadFailed, problem: upload.FormDescription}
	w.Results["douyin"] = u.results["douyin"]
	a.setUploadOutcome(u)
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	if err := tt.Click(Tf("Edit %s post", T(platformName("douyin")))); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if err := tt.Click(T("Description")); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Revised credits")
	settled(tt)
	if w.Posts["douyin"].Description != "Revised credits" || w.Posts["bilibili"].Description == "Revised credits" || a.settings.UploadPresets["douyin"] != nil {
		t.Fatal("editing the failed post changed another draft or preset")
	}
	if a.uploadAsk != nil || len(a.uploadQueue) != 0 || w.Results["bilibili"].State != uploadUncertain {
		t.Fatal("editing started a submission or unlocked another platform")
	}
}

// 旧稿标题超限时先留在预览页，主动采用短标题后只提交抖音原成片，保留简介和 B 站回执。
func TestUploadShortenDouyinTitle(t *testing.T) {
	a := newTestApp()
	tr := stageVideoTestTrack()
	tr.Name = "Northern Lights"
	tr.Artists = []music.Artist{{Name: "River"}, {Name: "Summer Orchestra"}}
	a.openStageVideoExport(tr)
	w := a.stageVideoDraft.work
	videoTestFile(t, w, true)
	a.settings.UploadSignedIn = map[string]bool{"douyin": true}
	post := w.Posts["douyin"]
	full := stageVideoUploadTitle(tr)
	post.Title, post.Description, post.Tags = full, full+"\n\nCredits", "Music,Live"
	w.Results["bilibili"] = &uploadResult{State: uploadConfirmed}
	w.Results["douyin"] = &uploadResult{State: uploadFailed, Title: full, FormError: upload.FormTitle, problem: upload.FormTitle}
	a.openVideoPublish(w)
	ch := posts(a)
	var calls []uploadAttempt
	fakeUpload(t, func(ctx context.Context, attempt uploadAttempt, _ upload.Progress) error {
		calls = append(calls, attempt)
		return nil
	})
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	review := T("Review Post") + " · " + T(platformName("douyin"))
	button, ok := tt.Find(review)
	if !ok {
		t.Fatal("missing post review")
	}
	tt.ClickAt(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
	settled(tt)
	if a.uploadAsk != nil || len(a.uploadQueue) != 0 || post.Title != full {
		t.Fatal("accepted or rewrote an overlong draft")
	}
	for _, label := range []string{T("Use short title"), review, T("I checked the account, video, cover and attribution"), T("Publish publicly")} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	}
	until(t, ch, func() bool { return len(a.uploadQueue) == 0 })
	if len(calls) != 1 || calls[0].platform != "douyin" || calls[0].video != w.Versions[1].Output || w.Results["bilibili"].State != uploadConfirmed {
		t.Fatal("retried the wrong platform or video")
	}
	if f := calls[0].fields; f.title != "River - Northern Lights" || f.description != full+"\n\nCredits" || !slices.Equal(f.tags, []string{"Music", "Live"}) {
		t.Fatalf("unexpected post: %+v", f)
	}
}

// 用实际弹窗和任务中心检查多平台、长简介和小窗口下的排版，不访问创作中心。
func TestUploadPipelineFrames(t *testing.T) {
	dir := framesDir(t)
	previous := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(previous) })
	a := newTestApp()
	tracks := framesTracks(a)
	a.playlists["10"] = &music.Playlist{ID: "10", Name: "Evening Walks", ImageURL: "cover:0", Mine: true, Tracks: tracks}
	a.route = route{page: pagePlaylist, src: "fake", id: "10"}
	a.settings.UploadTargets = "bilibili,douyin"
	a.settings.UploadSignedIn = map[string]bool{"bilibili": true, "douyin": true}
	a.settings.UploadPresets = map[string]*uploadPreset{
		"bilibili": {Title: "{song} - {artist}｜歌词舞台律动", Description: "由 oh-mygo-music 导出，舞台使用 Folia Major。\nhttps://github.com/zxbdzh/oh-mygo-music\nhttps://github.com/chthollyphile/folia-major", Tags: "音乐, 律动视频, 音乐可视化"},
		"douyin":   {Title: "{song}｜歌词舞台", Description: "{artist} · {song}", Tags: "歌词视频, 音乐分享"},
	}
	frame := func(name string, tt *ui.Tester) {
		// 这里直接构造任务状态，刷新已挂载窗口中的卡片和弹窗。
		bump(a.tasksRev)
		bump(a.exportRev)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		settled(tt)
		saveFrame(t, dir, name+".png", tt.Image())
	}
	a.settingsPage = "upload"
	frame("settings", ui.NewTester(a.settingsView, 800, 1020))
	frame("settings-small", ui.NewTester(a.settingsView, 640, 480))
	tt := ui.NewTester(a.view, 1120, 760)
	a.openStageVideoExport(tracks[0])
	frame("export", tt)
	w := a.stageVideoDraft.work
	videoTestFile(t, w, false)
	a.openVideoPublish(w)
	a.confirmVideoWorkUpload(w, uploadPlatforms[0])
	frame("confirm", tt)
	frame("confirm-small", ui.NewTester(a.view, 740, 480))
	a.uploadAsk = nil
	u := uploadForTest(t, a, tracks[0].Name)
	u.track = tracks[0]
	u.task.status = T(platformName("douyin")) + " · " + uploadStepText(upload.Waiting)
	u.task.cancel = func() {}
	u.results["bilibili"] = &uploadResult{State: uploadConfirmed, elapsed: 39 * time.Second, DefaultCover: true}
	u.results["douyin"] = &uploadResult{State: uploadActive, started: time.Now().Add(-24 * time.Second), Step: upload.Waiting}
	frame("active", tt)
	a.backgroundTasksOpen = false
	frame("collapsed", tt)
	a.backgroundTasksOpen = true
	u.results["douyin"].State = uploadUncertain
	u.results["douyin"].Title = a.uploadFieldsFor("douyin", u.track).title
	a.setUploadOutcome(u)
	v := uploadForTest(t, a, tracks[1].Name)
	v.results["bilibili"] = &uploadResult{State: uploadFailed, problem: upload.ErrBilibiliSignInRequired}
	v.results["douyin"] = &uploadResult{State: uploadConfirmed, elapsed: 42 * time.Second}
	a.setUploadOutcome(v)
	frame("attention", tt)
	tt.SetDark(true)
	frame("attention-dark", tt)
	a.uploadAsk = &uploadAsk{track: u.track, upload: u, review: &uploadPlatforms[1]}
	frame("review", tt)
}
