package app

import (
	"errors"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/upload"
)

// 录制有确定帧数，网页投稿只有阶段。这里始终保留每个平台最后一次的结果。
func (a *app) uploadCard(c *ui.Context, u *videoUpload) {
	task := u.task
	committed := false
	for _, platform := range uploadPlatforms {
		r := u.results[platform.id]
		if r == nil {
			continue
		}
		if r.State == uploadActive && (r.Step == upload.Submitting || r.Step == upload.Verifying) {
			committed = true
		}
		a.uploadPlatformRow(c, u, platform, r)
	}
	ui.Row(c).Height(28).PaddingStart(38).Gap(6).AlignItems(ui.Center).Children(func() {
		if ui.Button(c.Key("open-video"), T("Open")).FontSize(12).Padding(4, 10).Clicked() {
			if err := mygo.Shell.OpenPath(u.video); err != nil {
				a.toast = T("Could not open the video")
			}
		}
		ui.Box(c).Grow(1)
		if task.state == backgroundTaskRunning {
			label := T("Stop upload")
			if task.waiting {
				label = T("Cancel")
			}
			if committed {
				label = T("Stop waiting")
			}
			if u.stopping {
				label = T("Stopping upload…")
			}
			ui.Button(c.Key("cancel-upload"), label).FontSize(12).Padding(4, 10).Disabled(u.stopping).OnClick(task.cancel)
		} else if u.canUpload() {
			label := T("Upload")
			if task.retry != nil {
				label = T("Retry upload")
			}
			if ui.Button(c.Key("choose-upload"), label).FontSize(12).Padding(4, 10).Clicked() {
				a.requestStageVideoUpload(u)
			}
		}
		a.backgroundTaskMore(c, task, []backgroundTaskAction{
			{label: T("Show in Folder"), run: task.open},
			{label: T("Accounts & Upload"), run: a.openUploadSettings},
		})
	})
}

func (a *app) uploadPlatformRow(c *ui.Context, u *videoUpload, p uploadPlatform, r *uploadResult) {
	pal := a.pal
	label, color := T("Queued for upload"), pal.muted
	elapsed := r.elapsed
	switch r.State {
	case uploadActive:
		label, color = uploadStepText(r.Step), pal.text
		elapsed = time.Since(r.started)
		c.After(time.Second)
	case uploadConfirmed:
		label, color = T("Submitted"), pal.text
		if r.DefaultCover {
			label += " · " + T("Using default cover")
		}
	case uploadFailed:
		label, color = uploadProblem(r.problem, r.Step), pal.accent
	case uploadUncertain:
		label, color = T("Submission unconfirmed"), pal.accent
	case uploadCanceled:
		label = T("Canceled")
	}
	ui.Row(c.Key(p.id)).Height(25).Gap(7).PaddingStart(38).AlignItems(ui.Center).Children(func() {
		ui.Text(c, T(p.name)).FontSize(12).FontWeight(600).TextColor(pal.text).Shrink(0)
		ui.Text(c, label).FontSize(11.5).TextColor(color).SingleLine().MinWidth(0).Grow(1).Tooltip(label)
		switch {
		case r.State == uploadUncertain && u.task.state != backgroundTaskRunning:
			if ui.Button(c.Key("review-"+p.id), T("Review")).FontSize(12).Padding(3, 9).Label(Tf("Review %s submission", T(p.name))).Clicked() {
				a.uploadAsk = &uploadAsk{track: u.track, upload: u, review: &p}
			}
		case errors.Is(r.problem, upload.ErrSignInRequired), errors.Is(r.problem, upload.ErrBilibiliSignInRequired):
			if ui.Button(c.Key("signin-"+p.id), T("Sign In")).FontSize(12).Padding(3, 9).Clicked() {
				a.openUploadSignIn(p)
			}
		case errors.Is(r.problem, upload.ErrPendingVideos), errors.Is(r.problem, upload.ErrVerification):
			if ui.Button(c.Key("creator-"+p.id), T("Creator Center")).FontSize(12).Padding(3, 9).Clicked() {
				url := p.manageURL
				if errors.Is(r.problem, upload.ErrPendingVideos) {
					// 本地未提交视频的提示只出现在投稿页，留给用户自行处理。
					url = upload.BilibiliUploadURL
				}
				a.openCreatorPage(p, url)
			}
		case errors.Is(r.problem, upload.ErrForm):
			if ui.Button(c.Key("fix-"+p.id), T("Settings")).FontSize(12).Padding(3, 9).Clicked() {
				a.openUploadSettings()
			}
		case r.State == uploadActive || elapsed > 0:
			ui.Text(c, clock(elapsed)).FontSize(11.5).TextColor(pal.muted).Shrink(0)
		}
	})
}

// 结果未知时必须先由用户核对。即使确认平台没有收到，也只解锁重试，不在这里投稿。
func (a *app) resolveUpload(u *videoUpload, id string, found bool) {
	task, r := u.task, u.results[id]
	if task.removed || task.state == backgroundTaskRunning || r == nil || r.State != uploadUncertain {
		return
	}
	r.Step = ""
	if found {
		r.State = uploadConfirmed
	} else {
		r.State, r.problem = uploadFailed, errUploadNotSubmitted
	}
	task.state = backgroundTaskRunning
	a.setUploadOutcome(u)
	if !a.saveUploads() {
		a.toast = T("Cannot save progress · check disk space")
	}
}

func (a *app) uploadReviewDialog(c *ui.Context, ask *uploadAsk) {
	p, platform := a.pal, *ask.review
	open := true
	width, _ := c.Size()
	ui.DialogBase(c.Key("review-upload"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(min(width-32, 460)).Padding(20).Gap(12).Radius(16).Background(p.bg).Border(1, p.hairline).TextColor(p.text)
		ui.Text(c, Tf("Review %s submission", T(platform.name))).FontSize(17).FontWeight(700)
		title := ask.upload.results[platform.id].Title
		if title == "" {
			title = stageVideoUploadTitle(ask.track)
		}
		ui.Text(c, title).FontSize(14).FontWeight(600).MaxLines(3).Tooltip(title)
		ui.Text(c, T("Check published and pending posts before retrying. Stopping the wait cannot withdraw a submission.")).FontSize(13).LineHeight(1.45).TextColor(p.muted)
		if ui.Button(c.Key("creator"), T("Open Creator Center")).Clicked() {
			a.openCreatorPage(platform, platform.manageURL)
		}
		ui.Row(c).Gap(8).Wrap().Justify(ui.End).Children(func() {
			if ui.Button(c.Key("cancel"), T("Cancel")).Clicked() {
				open = false
			}
			if ui.Button(c.Key("missing"), T("Confirmed not submitted")).Clicked() {
				a.resolveUpload(ask.upload, platform.id, false)
				open = false
			}
			if ui.Button(c.Key("found"), T("I found the post")).Clicked() {
				a.resolveUpload(ask.upload, platform.id, true)
				open = false
			}
		})
	})
	if !open {
		a.uploadAsk = nil
	}
}
