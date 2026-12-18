package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"

	"mygo-music/internal/music"
	"mygo-music/internal/stagevideo"
	"mygo-music/internal/upload"
)

// 结果按平台保留。提交与回执之间退出，也必须先核对平台，不能把它当成普通失败。
type uploadResult struct {
	State        string           `json:"state"`
	Step         upload.Step      `json:"step,omitempty"`
	Title        string           `json:"title,omitempty"` // 重启后核对原稿，不能用后来修改的模板重算。
	DefaultCover bool             `json:"defaultCover,omitempty"`
	FormError    upload.FormError `json:"formError,omitempty"`
	Problem      string           `json:"problem,omitempty"` // 只留原因代码，重启后仍能说清该去登录还是去核对。
	started      time.Time
	elapsed      time.Duration
	problem      error // 运行时据此提供对应操作，不把页面错误写入恢复记录。
	handled      bool  // 已把用户送到创作者中心处理，界面不再重复催同一件事。
}

const (
	uploadQueued    = "queued"
	uploadActive    = "active"
	uploadConfirmed = "confirmed"
	uploadUncertain = "uncertain"
	uploadFailed    = "failed"
	uploadCanceled  = "canceled"
)

func (r *uploadResult) retryable() bool {
	return r.State == uploadFailed || r.State == uploadCanceled
}

// 旧版人工确认未提交后只留下失败状态和原题，重开时会被标为中断。允许再次核对，不能据此自动认定收稿。
func (r *uploadResult) canReview() bool {
	if r.State == uploadUncertain {
		return true
	}
	if r.State != uploadFailed || r.Step != "" || r.Title == "" || r.FormError != "" {
		return false
	}
	return errors.Is(r.problem, errUploadNotSubmitted) || errors.Is(r.problem, errUploadInterrupted)
}

// 任务卡拥有导出文件和平台结果。窗口、定时器和录制用的大块数据不跟随卡片。
type videoUpload struct {
	work           *videoWork
	task           *backgroundTask
	track          music.Track
	video          string
	cover          []byte
	size, modified int64
	results        map[string]*uploadResult
	posts          map[string]uploadPostFields
	cancel         context.CancelFunc
	stopping       bool
}

func (a *app) attachVideoUpload(task *backgroundTask, tr music.Track, path string, cover []byte) *videoUpload {
	u := &videoUpload{task: task, track: tr, video: path, cover: cover, results: make(map[string]*uploadResult)}
	if info, err := os.Stat(path); err == nil {
		u.size, u.modified = info.Size(), info.ModTime().UnixNano()
	}
	task.upload, task.progress, task.cancel = u, nil, nil
	task.open = func() { showDownloadedFile(path) }
	task.summary = T("Video saved")
	return u
}

func (u *videoUpload) canUpload() bool {
	for _, p := range uploadPlatforms {
		r := u.results[p.id]
		if u.work != nil {
			r = u.work.Results[p.id]
		}
		if r == nil || r.retryable() {
			return true
		}
	}
	return false
}

func (a *app) queueUpload(u *videoUpload, targets []string, fields map[string]uploadPostFields) {
	defer bump(a.tasksRev)
	task := u.task
	if task.removed || a.quitting || slices.Contains(a.uploadQueue, u) {
		return
	}
	if fields == nil {
		fields = a.uploadPostsFor(u.track, targets)
	}
	queued := false
	for _, p := range uploadPlatforms {
		if !slices.Contains(targets, p.id) {
			continue
		}
		if r := u.results[p.id]; r != nil && !r.retryable() {
			continue
		}
		if u.work != nil {
			if existing := u.work.Results[p.id]; existing != nil && !existing.retryable() {
				continue
			}
		}
		u.results[p.id] = &uploadResult{State: uploadQueued, Title: fields[p.id].title}
		if u.work != nil {
			u.work.Results[p.id] = u.results[p.id]
		}
		queued = true
	}
	if !queued {
		return
	}
	u.posts, u.stopping = fields, false
	task.generation++
	task.state, task.waiting, task.status = backgroundTaskRunning, true, T("Queued for upload")
	task.retry, task.failureAction, task.progress = nil, nil, nil
	task.cancel = func() { a.cancelUpload(u) }
	a.uploadQueue = append(a.uploadQueue, u)
	a.saveUploadState(u)
	if len(a.uploadQueue) == 1 {
		a.nextUpload(u)
	}
}

func (a *app) cancelUpload(u *videoUpload) {
	defer bump(a.tasksRev)
	if u.stopping || u.task.state != backgroundTaskRunning {
		return
	}
	u.stopping = true
	for _, r := range u.results {
		if r.State == uploadQueued {
			r.State = uploadCanceled
		}
	}
	if u.cancel != nil {
		u.cancel()
		u.task.status = T("Stopping upload…")
		return // 等窗口退出再释放队列，防止两次操作共用同一个页面。
	}
	if !u.task.removed {
		a.finishUpload(u)
	}
}

// 所有投稿用同一份浏览器账号。按任务和平台依次执行，各自拥有独立的超时和窗口。
func (a *app) nextUpload(u *videoUpload) {
	defer bump(a.tasksRev)
	if u.task.removed || a.quitting || len(a.uploadQueue) == 0 || a.uploadQueue[0] != u {
		return
	}
	for _, p := range uploadPlatforms {
		r := u.results[p.id]
		if r == nil || r.State != uploadQueued {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
		u.cancel = cancel
		r.State, r.started = uploadActive, time.Now()
		u.task.waiting = false
		u.task.status = Tf("Checking %s…", T(p.name))
		attempt := uploadAttempt{platform: p.id, video: u.video, size: u.size, modified: u.modified, cover: u.cover, fields: u.posts[p.id], show: a.settings.UploadShowWindow || uploadHeadful()}
		go a.runUpload(ctx, u, r, attempt, u.task.generation)
		return
	}
	a.finishUpload(u)
}

// 工作协程只读取本次尝试的快照。提交前必须等主线程把“可能已提交”写入磁盘。
func (a *app) runUpload(ctx context.Context, u *videoUpload, r *uploadResult, attempt uploadAttempt, generation uint64) {
	id := attempt.platform
	started := time.Now()
	log.Printf("upload: %s: starting", id)
	current := func() bool { return !u.task.removed && u.task.generation == generation && r.State == uploadActive }
	progress := func(step upload.Step) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		log.Printf("upload: %s: %s after %s", id, step, time.Since(started).Round(time.Second))
		ack := make(chan error, 1)
		a.post(func() {
			if !current() || u.stopping || ctx.Err() != nil {
				ack <- context.Canceled
				return
			}
			previous := r.Step
			r.Step = step
			if step == upload.DefaultCover {
				r.DefaultCover = true
			}
			if step == upload.Submitting && !a.saveUploadState(u) {
				r.Step = previous
				ack <- errUploadCheckpoint
				return
			}
			u.task.status = T(platformName(id)) + " · " + uploadStepText(step)
			bump(a.tasksRev)
			ack <- nil
		})
		select {
		case err := <-ack:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	err := uploadFileFunc(ctx, attempt, progress)
	elapsed := time.Since(started).Round(time.Second)
	if err != nil {
		log.Printf("upload: %s: failed after %s: %v", id, elapsed, err)
	} else {
		log.Printf("upload: %s: done in %s", id, elapsed)
	}
	a.post(func() {
		if !current() {
			return
		}
		u.cancel()
		u.cancel = nil
		r.elapsed = elapsed
		switch {
		case err == nil:
			r.State = uploadConfirmed
		case r.Step == upload.Submitting && errors.Is(err, upload.ErrNotClicked):
			// 最后一次检查明确拒绝点击，恢复记录也应允许修正后重试。
			r.Step, r.State, r.problem = upload.Waiting, uploadFailed, err
		case r.Step == upload.Submitting || r.Step == upload.Verifying:
			// 包括提交后由用户取消等待。此时平台可能已经收到了稿件。
			r.State = uploadUncertain
		case u.stopping || errors.Is(err, context.Canceled):
			r.State = uploadCanceled
		default:
			r.State, r.problem = uploadFailed, err
		}
		r.Problem = uploadProblemCode(r.problem)
		if r.State == uploadFailed {
			errors.As(r.problem, &r.FormError)
		}
		if errors.Is(err, upload.ErrSignInRequired) || errors.Is(err, upload.ErrBilibiliSignInRequired) {
			a.setUploadSignedIn(id, false)
		} else if err == nil {
			a.setUploadSignedIn(id, true)
		}
		a.saveUploadState(u)
		a.nextUpload(u)
	})
}

func (a *app) finishUpload(u *videoUpload) {
	idx := slices.Index(a.uploadQueue, u)
	if idx >= 0 {
		a.uploadQueue = slices.Delete(a.uploadQueue, idx, idx+1)
	}
	u.posts = nil
	a.setUploadOutcome(u)
	a.saveUploadState(u)
	if idx == 0 && len(a.uploadQueue) > 0 {
		a.nextUpload(a.uploadQueue[0])
	}
}

func (a *app) setUploadOutcome(u *videoUpload) {
	defer bump(a.tasksRev)
	task := u.task
	task.waiting = false
	task.retry = nil
	var done []string
	var uncertain, failed, stopped bool
	for _, p := range uploadPlatforms {
		if r := u.results[p.id]; r != nil {
			switch r.State {
			case uploadConfirmed:
				done = append(done, p.id)
			case uploadUncertain:
				uncertain = true
			case uploadFailed:
				failed = true
			case uploadCanceled:
				stopped = true
			}
		}
	}
	switch {
	case uncertain:
		task.update(task.generation, backgroundTaskFailed, T("Check submission in Creator Center"))
	case failed:
		task.update(task.generation, backgroundTaskFailed, T("Video saved · upload incomplete"))
	case stopped:
		task.update(task.generation, backgroundTaskCanceled, T("Upload stopped · video saved"))
	default:
		task.update(task.generation, backgroundTaskSucceeded, Tf("Uploaded to %s", platformNames(done)))
	}
	if failed || stopped {
		task.retry = func() { a.requestStageVideoUpload(u) }
	}
}

type uploadAttempt struct {
	platform, video string
	size, modified  int64
	fields          uploadPostFields
	cover           []byte
	show            bool
}

var (
	uploadFileFunc      = uploadExportedVideo
	errUploadFile       = errors.New("export missing or replaced")
	errUploadCheckpoint = errors.New("could not save upload state")
)

func uploadExportedVideo(ctx context.Context, attempt uploadAttempt, progress upload.Progress) error {
	// 用户可能用同一路径重新导出另一首歌。旧卡绝不能把新文件按原来的标题发出。
	info, err := os.Stat(attempt.video)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() != attempt.size || info.ModTime().UnixNano() != attempt.modified {
		return errUploadFile
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	fields := attempt.fields
	if fields.title == "" {
		return upload.FormTitle
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Hidden: !attempt.show, Width: 1180, Height: 900, UseContentSize: true,
		Page: mygo.PageOptions{BackgroundThrottling: mygo.ThrottlingOff, Untrusted: true},
	})
	if w == nil {
		return errors.New("upload: webview unavailable")
	}
	defer w.Destroy()
	// 重启后任务只保留成片路径：两种平台都要一帧成片当封面，B 站要两种比例，抖音不设封面会被拒绝发布。
	if len(attempt.cover) == 0 {
		base, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			return err
		}
		ffmpeg, ok := stagevideo.FindFFmpeg(base)
		if !ok {
			return errors.New("upload: ffmpeg unavailable for video cover")
		}
		attempt.cover, err = stagevideo.CoverFrame(ctx, ffmpeg, attempt.video)
		if err != nil {
			return err
		}
	}
	dir, err := os.MkdirTemp("", "mygo-upload-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cover := filepath.Join(dir, "cover.jpg")
	if err := os.WriteFile(cover, attempt.cover, 0600); err != nil {
		return err
	}
	if attempt.platform == "douyin" {
		return upload.PublishDouyin(ctx, w, attempt.video, upload.Post{Title: fields.title, Description: fields.description, Tags: fields.tags, Cover: cover, Progress: progress})
	}
	if attempt.platform != "bilibili" {
		return fmt.Errorf("unknown upload platform %q", attempt.platform)
	}
	post := upload.BilibiliPost{Video: attempt.video, Title: fields.title, Tags: fields.tags, Description: fields.description, Cover: cover, Progress: progress}
	return upload.PublishBilibili(ctx, w, post)
}
