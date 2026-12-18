package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/upload"
)

func fakeUpload(t *testing.T, f func(context.Context, uploadAttempt, upload.Progress) error) {
	t.Helper()
	prev := uploadFileFunc
	uploadFileFunc = f
	t.Cleanup(func() { uploadFileFunc = prev })
}

func uploadForTest(t *testing.T, a *app, name string) *videoUpload {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".mp4")
	if err := os.WriteFile(path, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	return a.attachVideoUpload(a.newBackgroundTask(name, "stage"), song(name, name), path, nil)
}

// 两个平台互不连累。第一次已确认的稿件不会因为重试或同一回调执行两次而重复发布。
func TestUploadRetriesOnlyFailedPlatform(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	u := uploadForTest(t, a, "demo")
	var calls []string
	fakeUpload(t, func(ctx context.Context, attempt uploadAttempt, progress upload.Progress) error {
		calls = append(calls, attempt.platform)
		if len(calls) == 1 {
			return upload.ErrBilibiliSignInRequired
		}
		if err := progress(upload.Submitting); err != nil {
			return err
		}
		return progress(upload.Verifying)
	})
	both := []string{"bilibili", "douyin", "douyin"}
	a.queueUpload(u, both, nil)
	a.queueUpload(u, both, nil)
	until(t, ch, func() bool { return len(a.uploadQueue) == 0 })
	if u.task.state != backgroundTaskFailed || u.task.retry == nil || u.results["douyin"].State != uploadConfirmed || u.results["bilibili"].State != uploadFailed {
		t.Fatalf("partial result = %+v", u.task)
	}
	u.task.retry()
	if a.uploadAsk == nil || !slices.Equal(a.uploadAsk.targets, []string{"bilibili"}) {
		t.Fatal("retry also selected the completed platform")
	}
	a.uploadAsk.run(both)
	until(t, ch, func() bool { return len(a.uploadQueue) == 0 })
	if !slices.Equal(calls, []string{"bilibili", "douyin", "bilibili"}) || u.task.state != backgroundTaskSucceeded || len(a.backgroundTasks) != 1 || u.canUpload() {
		t.Fatalf("after retry: %v, %+v", calls, u.task)
	}
}

// 等待回执时退出，重启只能展示待核对的稿件，不能自动补投或丢掉后面排队的目标。
func TestUploadCrashAtSubmit(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	path := filepath.Join(t.TempDir(), "pending.json")
	a.restoreUploads(path)
	u := uploadForTest(t, a, "demo")
	a.uploadPreset("bilibili").Title = "{song} - Live"
	fakeUpload(t, func(ctx context.Context, attempt uploadAttempt, progress upload.Progress) error {
		if err := progress(upload.Submitting); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	})
	a.queueUpload(u, []string{"bilibili", "douyin"}, nil)
	until(t, ch, func() bool { return u.results["bilibili"].Step == upload.Submitting })
	a.stopBackgroundTasks()
	runPost(t, ch)
	b := newTestApp()
	b.restoreUploads(path)
	if len(b.backgroundTasks) != 1 || len(b.uploadQueue) != 0 {
		t.Fatal("restart should restore a single paused card")
	}
	task := b.backgroundTasks[0]
	if task.state != backgroundTaskFailed || task.upload.results["bilibili"].State != uploadUncertain || task.retry == nil {
		t.Fatalf("restored: %+v", task)
	}
	if task.upload.results["bilibili"].Title != "demo - Live" {
		t.Fatal("restart lost the original submission title")
	}
	task.retry()
	if !slices.Equal(b.uploadAsk.targets, []string{"douyin"}) {
		t.Fatal("automatically retrying an uncertain post")
	}
	b.removeBackgroundTask(task)
	c := newTestApp()
	c.restoreUploads(path)
	if len(c.backgroundTasks) != 0 {
		t.Fatal("removed card returned after restart")
	}
	if _, err := os.Stat(u.video); err != nil {
		t.Fatal(err)
	}
}

// 排队时取消不能挤掉当前任务，正在上传时取消必须同时停止后续平台。
func TestUploadCancelActiveAndQueued(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	first, skipped, last := uploadForTest(t, a, "first"), uploadForTest(t, a, "skip"), uploadForTest(t, a, "last")
	var calls []string
	fakeUpload(t, func(ctx context.Context, attempt uploadAttempt, progress upload.Progress) error {
		calls = append(calls, attempt.fields.title)
		if err := progress(upload.Transferring); err != nil {
			return err
		}
		if attempt.video == first.video {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	})
	a.queueUpload(first, []string{"bilibili", "douyin"}, nil)
	until(t, ch, func() bool { return first.results["bilibili"].Step == upload.Transferring })
	a.queueUpload(skipped, []string{"douyin"}, nil)
	a.queueUpload(last, []string{"bilibili"}, nil)
	if !last.task.waiting || !skipped.task.waiting {
		t.Fatal("two uploads ran at once")
	}
	skipped.task.cancel()
	first.task.cancel()
	until(t, ch, func() bool { return len(a.uploadQueue) == 0 })
	if !slices.Equal(calls, []string{"first", "last"}) || first.task.state != backgroundTaskCanceled || skipped.task.state != backgroundTaskCanceled || last.task.state != backgroundTaskSucceeded {
		t.Fatalf("calls: %v, state: %d %d %d", calls, first.task.state, skipped.task.state, last.task.state)
	}
}

// 提交记录写不进去时必须在点击之前失败，保留原文件和重试入口。
func TestUploadCheckpointFailure(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	u := uploadForTest(t, a, "demo")
	a.uploadHistoryPath = filepath.Join(u.video, "not-a-directory.json")
	clicked := false
	fakeUpload(t, func(ctx context.Context, attempt uploadAttempt, progress upload.Progress) error {
		if err := progress(upload.Submitting); err != nil {
			return err
		}
		clicked = true
		return nil
	})
	a.queueUpload(u, []string{"douyin"}, nil)
	until(t, ch, func() bool { return len(a.uploadQueue) == 0 })
	if clicked || u.task.state != backgroundTaskFailed || !u.results["douyin"].retryable() {
		t.Fatal("submitted despite an unwritable checkpoint")
	}
}

// 表单重置时网页能明确拒绝点击，重启后也不应要求用户去找从未发出的稿件。
func TestUploadBlockedBeforeClick(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	path := filepath.Join(t.TempDir(), "pending.json")
	a.restoreUploads(path)
	u := uploadForTest(t, a, "demo")
	fakeUpload(t, func(ctx context.Context, attempt uploadAttempt, progress upload.Progress) error {
		if err := progress(upload.Submitting); err != nil {
			return err
		}
		return errors.Join(upload.ErrNotClicked, upload.FormDescription)
	})
	a.queueUpload(u, []string{"bilibili"}, nil)
	until(t, ch, func() bool { return len(a.uploadQueue) == 0 })
	if r := u.results["bilibili"]; !r.retryable() || !errors.Is(r.problem, upload.ErrForm) {
		t.Fatal("form refusal was reported as a possible submission")
	}
	b := newTestApp()
	b.restoreUploads(path)
	if len(b.backgroundTasks) != 1 || b.backgroundTasks[0].retry == nil || len(b.uploadQueue) != 0 {
		t.Fatal("restart did not keep a manual retry")
	}
	if r := b.backgroundTasks[0].upload.results["bilibili"]; r == nil || !errors.Is(r.problem, upload.FormDescription) {
		t.Fatal("restart lost the failed field")
	}
}

// 同一路径被下一首歌覆盖后，旧卡补投必须在打开浏览器之前失败。
func TestUploadReplacedFile(t *testing.T) {
	u := uploadForTest(t, newTestApp(), "demo")
	if err := os.WriteFile(u.video, []byte("different video"), 0600); err != nil {
		t.Fatal(err)
	}
	err := uploadExportedVideo(t.Context(), uploadAttempt{video: u.video, size: u.size, modified: u.modified}, nil)
	if !errors.Is(err, errUploadFile) {
		t.Fatal(err)
	}
}

// 导出失败后的「重试」也要确认公开投稿，取消后仍能在原卡改成仅导出。
func TestStageVideoRetryUsesOriginalCard(t *testing.T) {
	a := newTestApp()
	a.settings.UploadSkipPublicConfirm = true
	prev, find := startStageVideoFunc, findStageVideoFFmpeg
	t.Cleanup(func() { startStageVideoFunc, findStageVideoFFmpeg = prev, find })
	findStageVideoFFmpeg = func(string) (string, bool) { return "ffmpeg", true }
	starts := 0
	startStageVideoFunc = func(a *app, tr music.Track, output string, opts stageVideoOptions) (*stageVideoJob, error) {
		starts++
		if starts == 1 {
			return nil, errors.New("start")
		}
		a.stageVideo = &stageVideoJob{track: tr, outputPath: output, options: opts, recordDone: make(chan struct{})}
		return a.stageVideo, nil
	}
	d := stageVideoDraftForTest(a)
	d.targets = []string{"douyin"}
	d.posts = a.uploadPostsFor(d.track, d.targets)
	output := filepath.Join(t.TempDir(), "demo.mp4")
	a.beginStageVideoTask(d, output)
	task := a.backgroundTasks[0]
	retry := task.retry
	tt := ui.NewTester(a.view, 960, 680)
	settled(tt)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settled(tt)
	}
	label := Tf("Retry task: %s", task.title)
	click(label)
	if starts != 1 || a.uploadAsk == nil || !slices.Equal(a.uploadAsk.targets, d.targets) {
		t.Fatal("retry bypassed the public upload preview")
	}
	click(T("Cancel"))
	a.uploadPreset("douyin").Title = "{song} - Live"
	click(label)
	click(T("Export and publish"))
	if starts != 2 || a.stageVideo == nil || a.stageVideo.task != task || a.stageVideo.options.posts["douyin"].title != "甲 - Live" {
		t.Fatal("retry lost the previewed post or created a second card")
	}
	cancel := task.cancel
	a.finishStageVideoRecording(a.stageVideo, errors.New("render"))
	retry()
	if a.uploadAsk != nil || starts != 2 {
		t.Fatal("stale callback reopened the first retry")
	}
	settled(tt)
	click(label)
	click(T("Export only"))
	cancel()
	if starts != 3 || len(a.backgroundTasks) != 1 || a.stageVideo == nil || a.stageVideo.outputPath != output || a.stageVideo.task != task || len(a.stageVideo.options.targets) != 0 || len(a.stageVideo.options.posts) != 0 {
		t.Fatal("local retry duplicated the export or kept a public target")
	}
	task.cancel()
}

// 原路径已被另一条视频占用时，取消另存必须保留原文件和失败卡，不能直接开始编码。
func TestStageVideoRetryChecksOccupiedPath(t *testing.T) {
	a := newTestApp()
	d := stageVideoDraftForTest(a)
	d.retryTask = a.newBackgroundTask(d.track.Name, "stage")
	path := filepath.Join(t.TempDir(), "claimed.mp4")
	if err := os.WriteFile(path, []byte("another export"), 0600); err != nil {
		t.Fatal(err)
	}
	prevSave, prevFind := saveStageVideoAs, findStageVideoFFmpeg
	t.Cleanup(func() { saveStageVideoAs, findStageVideoFFmpeg = prevSave, prevFind })
	asked := false
	saveStageVideoAs = func(*app, string, string) (string, error) { asked = true; return "", nil }
	findStageVideoFFmpeg = func(string) (string, bool) { t.Fatal("started an unconfirmed overwrite"); return "", false }
	a.failStageVideoTask(d, path, "failed")
	d.retryTask.retry()
	if !asked || d.retryTask.state != backgroundTaskFailed || a.stageVideo != nil {
		t.Fatal("canceling the new destination did not leave the task alone")
	}
}

// 页面主动报错后释放导出槽位，晚到的成功回调不能启动投稿或覆盖失败结果。
func TestStageVideoRendererErrorDoesNotUpload(t *testing.T) {
	a := newTestApp()
	job := &stageVideoJob{task: a.newBackgroundTask("demo", "stage"), recordDone: make(chan struct{}), options: stageVideoOptions{targets: []string{"bilibili"}}}
	a.stageVideo = job
	a.stageVideoAction(job, "error", 0, nil)
	a.finishStageVideoRecording(job, nil)
	if a.stageVideo != nil || job.task.state != backgroundTaskFailed || job.task.retry == nil || job.task.upload != nil || job.recordDone != nil {
		t.Fatalf("after renderer error: %+v", job.task)
	}
}

// 抖音登录失效时投稿只走得到检查账号。重启后仍要说「登录后重试」，不能变成上次中断，让人去创作中心找一份没提交过的稿件。
func TestUploadSignInFailureSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "works.json")
	a := newTestApp()
	ch := posts(a)
	a.restoreVideoWorks(path)
	a.openStageVideoExport(stageVideoTestTrack())
	w := a.stageVideoDraft.work
	videoTestFile(t, w, false)
	fakeUpload(t, func(ctx context.Context, attempt uploadAttempt, progress upload.Progress) error {
		if err := progress(upload.Checking); err != nil {
			return err
		}
		return upload.ErrSignInRequired
	})
	u := a.attachVideoUpload(a.newBackgroundTask(w.Track.Name, T("Stage video")), w.Track, w.Versions[0].Output, nil)
	u.work = w
	a.queueUpload(u, []string{"douyin"}, nil)
	until(t, ch, func() bool { return len(a.uploadQueue) == 0 })
	if state := u.results["douyin"].State; state != uploadFailed {
		t.Fatalf("state = %q", state)
	}

	b := newTestApp()
	b.restoreVideoWorks(path)
	r := b.videoWorks[0].Results["douyin"]
	if got, want := uploadResultText(r), uploadProblem(upload.ErrSignInRequired, upload.Checking); got != want {
		t.Fatalf("restart turned the sign-in failure into %q, want %q", got, want)
	}
	if r.canReview() {
		t.Fatal("asks to review a submission that never started")
	}
}
