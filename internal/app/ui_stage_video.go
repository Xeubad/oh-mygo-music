package app

import (
	"log"
	"os"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/stagevideo"
)

// stageVideoPending 是一次等用户确认下载编码器的导出。
type stageVideoPending struct {
	draft  stageVideoDraft
	output string
}

// findStageVideoFFmpeg 可被 UI 测试替换，避免测试环境真的查系统 ffmpeg。
var findStageVideoFFmpeg = stagevideo.FindFFmpeg

// stageVideoDraft 是导出面板里正在选的值；开始导出前不写回任何全局设置。
type stageVideoDraft struct {
	open      *ui.Signal[bool]
	track     music.Track
	style     string
	bg        string
	intensity string
	language  string
	snapshot  stageVideoLook
	beats     bool
	lyrics    bool
	height    int
	// portrait 为真时输出竖屏 9:16；舞台仍按横屏渲染，编码时上下补虚化背景。
	portrait bool
	// targets 是这次导出后要投稿的平台；空表示只导出不上传。
	targets   []string
	posts     map[string]uploadPostFields
	retryTask *backgroundTask // 经过编码器下载确认后仍复用原卡。
}

func (a *app) openStageVideoExport(tr music.Track) {
	if a.stageVideo != nil {
		a.toast = T("A stage video is already exporting")
		return
	}
	a.stageVideoDraft = a.stageVideoDraftFor(tr, false)
	bump(a.exportRev)
}

// stageVideoDraftFor 取当前舞台的设置做导出草稿。直接导出（followStage）
// 的语言和强度都跟随舞台，不沿用上次导出面板里的选择。
func (a *app) stageVideoDraftFor(tr music.Track, followStage bool) stageVideoDraft {
	track := a.stageVideoTrack(&tr)
	look := a.stageLookFor(track)
	if !followStage && !a.tryingStage(a.stageSong(track)) {
		if look.Intensity == "" || look.Intensity == "standard" {
			look.Intensity = "lively"
		}
		if stored := a.settings.StageVideoLanguage; stored != "" {
			look.Language = stageVideoLanguage(stored)
		}
	}
	return stageVideoDraft{
		open: ui.NewSignal(!followStage), track: tr,
		style: look.Style, bg: look.Background, intensity: look.Intensity, language: look.Language,
		snapshot: a.stageVideoLookFor(tr, stageVideoOptions{intensity: look.Intensity, language: look.Language}),
		beats:    a.settings.StageBeatMode == "on",
		lyrics:   true,
		height:   1080,
		targets:  a.uploadTargets(),
	}
}

// exportStageVideoNow 按当前舞台直接导出当前歌，不打开选项面板。
func (a *app) exportStageVideoNow() {
	tr := a.pl.Current()
	if tr == nil || tr.ShowID != "" {
		a.toast = T("No song to export")
		return
	}
	if a.stageVideo != nil {
		a.toast = T("A stage video is already exporting")
		return
	}
	a.beginStageVideoExport(a.stageVideoDraftFor(*tr, true))
}

func stageVideoLanguage(id string) string {
	if id == "bilingual" {
		return ""
	}
	return id
}

func stageVideoLanguageID(language string) string {
	if language == "" {
		return "bilingual"
	}
	return language
}

func stageVideoLanguageLabel(language string) string {
	for _, option := range stageLanguages {
		if option.id == language {
			return T(option.label)
		}
	}
	return T("Bilingual")
}

func (a *app) stageVideoBackgroundButton(d *stageVideoDraft, choices *ui.Signal[int]) ui.Element {
	bg := d.bg
	if bg == "" {
		bg = "latent"
	}
	return pillButton(iconDown, stageBackgroundLabel(bg), a.pal.sidebar, a.pal.text).Key("video-bg").
		Label(T("Stage background")).
		Menu(func(m *ui.Menu) {
			for _, item := range stageBackgrounds {
				m.Item(T(item.label)).Radio(item.id == bg).OnClick(func() {
					d.bg = item.id
					bump(choices)
				})
			}
		})
}

func (a *app) stageVideoDialog() {
	c := ui.Current()
	d := &a.stageVideoDraft
	if !ensureSignal(&d.open).Peek() {
		return
	}

	p := a.pal
	open := d.open
	choices := ui.NewSignal(0)
	expanded := ui.NewSignal(false)
	styleScroll := ui.NewScrollState()
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		ui.Dynamic(func() {
			choices.Get()
			a.settingsRev.Get()
			sz := c.Size().Get()
			width, h := min(816, sz.Width-32), sz.Height
			backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.5)))
			panel.Style(s.Width(width), s.Height(min(620, h-32)), s.Padding(16, 20), s.Gap(12),
				s.Radius(16), s.Background(p.bg), s.BorderWidth(1), s.BorderColor(p.hairline), s.TextColor(p.text))
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Text(T("Export Stage Video")).Style(s.FontSize(20), s.FontWeight(700))
					label := d.track.Name
					if artists := d.track.ArtistNames(); artists != "" {
						label += " · " + artists
					}
					ui.Text(label).Style(s.FontSize(12.5), s.TextColor(p.muted), s.SingleLine(true))
				})
				iconButton(iconX, 18, p.muted, T("Close")).Key("close").OnClick(func() {
					open.Set(false)
				})
			})
			// 和律动设置用同一个带预览、可折叠分组的样式网格。
			a.stageStyleGrid("video-styles", width >= stageTwoColumnWidth, d.style, expanded, styleScroll, func(id string) {
				d.style = id
				bump(choices)
			}, nil)
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				a.stageVideoBackgroundButton(d, choices)
				ui.Text(T("Motion")).Style(s.FontSize(12.5), s.TextColor(p.muted))
				for _, option := range []struct{ id, label string }{
					{"gentle", "Gentle"}, {"lively", "Lively"}, {"", "Off"},
				} {
					button := pillButton(nil, T(option.label), p.sidebar, p.text).Key("video-motion-" + option.label).
						Label(T(option.label))
					if d.intensity == option.id {
						button.Style(s.BorderWidth(1), s.BorderColor(p.accent))
					}
					button.OnClick(func() {
						d.intensity = option.id
						bump(choices)
					})
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
				switchSetting(&d.beats, T("Beat effects"), nil).Key("video-beats")
				switchSetting(&d.lyrics, T("Lyrics"), func() { bump(choices) }).Key("video-lyrics")
				language := pillButton(iconDown, stageVideoLanguageLabel(d.language), p.sidebar, p.text).Key("video-language").
					Label(T("Stage Language")).Disabled(!d.lyrics)
				language.Menu(func(m *ui.Menu) {
					for _, option := range stageLanguages {
						item := m.Item(T(option.label)).Radio(stageVideoLanguageID(d.language) == stageVideoLanguageID(option.id))
						if option.id == "translation" {
							item.Subtitle(T("Use original lyrics when a translation is missing"))
						}
						item.OnClick(func() { d.language = option.id; bump(choices) })
					}
				})
				ui.Spacer()
				// 画幅先选：竖屏仍按横屏渲染，编码时再补成 9:16。
				for _, option := range []struct {
					portrait bool
					label    string
				}{{false, "Landscape"}, {true, "Portrait"}} {
					label := T(option.label)
					button := pillButton(nil, label, p.sidebar, p.text).Key("video-frame-" + option.label).
						Label(label)
					if d.portrait == option.portrait {
						button.Style(s.BorderWidth(1), s.BorderColor(p.accent))
					}
					portrait := option.portrait
					button.OnClick(func() {
						d.portrait = portrait
						bump(choices)
					})
				}
				for _, option := range []struct {
					height int
					label  string
				}{{1080, "1080p"}, {720, "720p"}} {
					button := pillButton(nil, option.label, p.sidebar, p.text).Key("video-size-" + option.label).
						Label(option.label)
					if d.height == option.height {
						button.Style(s.BorderWidth(1), s.BorderColor(p.accent))
					}
					button.OnClick(func() {
						d.height = option.height
						bump(choices)
					})
				}
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
				ui.Text(T("Upload to")).Style(s.FontSize(12.5), s.TextColor(p.muted))
				for _, platform := range uploadPlatforms {
					id := platform.id
					checked := ui.NewSignal(uploadTargetChosen(d.targets, id))
					ui.Checkbox(checked, T(platform.name)).Key("video-upload-" + id).OnChange(func() {
						d.targets = toggleUploadTarget(d.targets, id)
						bump(choices)
					})
					ui.Text(a.uploadAccountStatus(id, a.uploadAccount(id))).Style(s.FontSize(11.5), s.TextColor(p.muted))
				}
				ui.Spacer()
				ui.Button(T("Accounts & Upload")).Key("upload-settings").Style(s.FontSize(12)).OnClick(a.openUploadSettings)
			})
			label, info := T("Export"), T("Save an MP4 locally. You can upload it later from Background Tasks.")
			if len(d.targets) > 0 {
				label, info = T("Continue"), T("Review your posts before exporting.")
				if a.settings.UploadSkipPublicConfirm {
					label, info = T("Export and publish"), Tf("The video will be public on %s straight away.", platformNames(d.targets))
				}
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(info).Style(s.FontSize(12), s.TextColor(p.muted), s.Grow(1), s.MinWidth(0), s.MaxLines(2))
				ui.Button(T("Cancel")).Key("cancel").OnClick(func() { open.Set(false) })
				ui.Button(label).Key("start").OnClick(func() {
					a.beginStageVideoExport(*d)
					open.Set(false)
				})
			})
		})
	})
}

func (a *app) beginStageVideoExport(d stageVideoDraft) {
	ensureSignal(&a.stageVideoDraft.open).Set(false)
	a.reviewStageVideoExport(d, "")
}

// 任务卡只写着「重试」，不能凭这次点击直接公开发布。确认时固定本次预览过的内容。
func (a *app) reviewStageVideoExport(d stageVideoDraft, output string) {
	run := func(targets []string) {
		d.targets = targets
		d.posts = a.uploadPostsFor(d.track, targets)
		a.exportStageVideoDraft(d, output)
	}
	if len(d.targets) > 0 && (d.retryTask != nil || !a.settings.UploadSkipPublicConfirm) {
		defer bump(a.exportRev)
		a.uploadAsk = &uploadAsk{track: d.track, targets: d.targets, canRemember: d.retryTask == nil, run: run}
		return
	}
	run(d.targets)
}

func (a *app) exportStageVideoDraft(d stageVideoDraft, previousOutput string) {
	// 重试可以沿用空闲路径。如果已有其他成片占用，重新选择，不能静默覆盖。
	if previousOutput != "" {
		if _, err := os.Stat(previousOutput); os.IsNotExist(err) {
			a.startStageVideoTask(d, previousOutput)
			return
		}
	}
	output, err := a.pickStageVideoOutput(d.track)
	if err != nil {
		a.toast = T("Could not choose where to save")
		return
	}
	if output == "" {
		return
	}
	// 记住这次勾的平台，下次导出面板默认沿用。
	a.setUploadTargets(d.targets)
	a.settings.StageVideoLanguage = stageVideoLanguageID(d.language)
	if err := a.settings.save(); err != nil {
		log.Printf("stage video: saving the language: %v", err)
	}
	a.startStageVideoTask(d, output)
}

func stageVideoOptionsOf(d stageVideoDraft) stageVideoOptions {
	return stageVideoOptions{
		style: d.style, bg: d.bg, intensity: d.intensity,
		language: d.language, snapshot: d.snapshot, beats: d.beats, lyrics: d.lyrics, height: d.height,
		targets: d.targets, posts: d.posts, portrait: d.portrait,
	}
}

// startStageVideoFunc 可被 UI 测试替换，避免在无窗口的测试里创建 WebView。
var startStageVideoFunc func(a *app, tr music.Track, output string, options stageVideoOptions) (*stageVideoJob, error)

func init() {
	startStageVideoFunc = func(a *app, tr music.Track, output string, options stageVideoOptions) (*stageVideoJob, error) {
		return a.startStageVideo(tr, output, options)
	}
}

func (a *app) startStageVideoTask(d stageVideoDraft, output string) {
	// 编码器要下载时先问用户，不在后台悄悄拉 80MB。
	if output != "" && !a.stageVideoFFmpegReady() {
		a.stageVideoDownload = &stageVideoPending{draft: d, output: output}
		bump(a.exportRev)
		return
	}
	a.beginStageVideoTask(d, output)
}

// stageVideoFFmpegReady 报告系统或已下载的位置有没有可用的 ffmpeg。
func (a *app) stageVideoFFmpegReady() bool {
	base, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return false
	}
	_, ok := findStageVideoFFmpeg(base)
	return ok
}

func (a *app) beginStageVideoTask(d stageVideoDraft, output string) {
	defer bump(a.tasksRev)
	if a.stageVideo != nil {
		a.toast = T("A stage video is already exporting")
		return
	}
	task := d.retryTask
	if task == nil {
		task = a.newBackgroundTask(d.track.Name, T("Stage video"))
		d.retryTask = task
	} else {
		if task.removed || task.state != backgroundTaskFailed || task.upload != nil {
			return
		}
		task.generation++
		task.state, task.retry = backgroundTaskRunning, nil
	}
	generation := task.generation
	task.status = T("Preparing…")
	job, err := startStageVideoFunc(a, d.track, output, stageVideoOptionsOf(d))
	if err != nil {
		a.failStageVideoTask(d, output, T("Could not start the export"))
		a.toast = T("Could not start the export")
		return
	}
	job.task = task
	if job.status == "" {
		job.status = T("Preparing…")
	}
	task.status = job.status
	task.cancel = func() {
		if task.update(generation, backgroundTaskCanceled, T("Canceled")) {
			a.stopStageVideo(job)
		}
	}
}

func (a *app) updateStageVideoTask(job *stageVideoJob) {
	if job.task == nil || job.task.state != backgroundTaskRunning || job.task.removed || job.task.upload != nil {
		return
	}
	if job.recordErr != nil {
		// 只保留导出配置，避免失败的卡片一直持有歌词、封面和整首频谱。
		a.failStageVideoTask(retryStageVideoDraft(job), job.outputPath, T("Could not export the video"))
		return
	}
	if job.recordDone != nil {
		job.task.status = job.status
		bump(a.tasksRev)
		return
	}
	// 从这里起不再持有舞台场景和音频。补投和重试只使用导出的 MP4。
	u := a.attachVideoUpload(job.task, job.track, job.outputPath, job.cover)
	if len(job.options.targets) == 0 {
		job.task.update(job.task.generation, backgroundTaskSucceeded, T("Video exported"))
		return
	}
	a.queueUpload(u, job.options.targets, job.options.posts)
}

func (a *app) failStageVideoTask(d stageVideoDraft, output, status string) {
	defer bump(a.tasksRev)
	task := d.retryTask
	generation := task.generation
	task.update(generation, backgroundTaskFailed, status)
	task.retry = func() {
		if task.removed || task.generation != generation || task.state != backgroundTaskFailed || a.uploadAsk != nil {
			return
		}
		a.reviewStageVideoExport(d, output)
	}
}

func retryStageVideoDraft(job *stageVideoJob) stageVideoDraft {
	o := job.options
	return stageVideoDraft{track: job.track, style: o.style, bg: o.bg, intensity: o.intensity,
		language: o.language, snapshot: o.snapshot, beats: o.beats, lyrics: o.lyrics, height: o.height, portrait: o.portrait,
		targets: o.targets, retryTask: job.task}
}

// stageVideoDownloadDialog 在下载编码器前问用户一次，说明大小和来源。
func (a *app) stageVideoDownloadDialog() {
	pending := a.stageVideoDownload
	if pending == nil {
		return
	}
	p := a.pal
	open := ui.NewSignal(true)
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.35)))
		panel.Style(s.Width(400), s.Padding(24), s.Radius(18), s.Gap(12), s.Background(p.bg),
			s.BorderWidth(1), s.BorderColor(p.hairline), s.Shadow(s.BoxShadow{Y: 24, Blur: 60, Spread: -12, Color: s.RGBA(0, 0, 0, 0.4)}),
			s.Enter(s.Scale(0.94)), s.Exit(s.Scale(0.96)), ui.Animate(&ui.Transition{Animation: ui.Snappy, Pose: true}))
		ui.Text(T("Download the video encoder?")).Style(s.FontSize(17), s.FontWeight(700))
		ui.Text(T("Exporting a stage video needs ffmpeg (about 80 MB). It is downloaded once and stays on this computer.")).Style(s.FontSize(13), s.TextColor(p.muted), s.LineHeight(1.45))
		ui.Text(T("Downloads from a mirror when one answers, and checks the file with SHA-256.")).Style(s.FontSize(12), s.TextColor(p.muted), s.LineHeight(1.4))
		ui.Row().Style(s.Gap(10), s.Justify(s.End), s.Margin(8, 0, 0, 0)).Children(func() {
			pillButton(nil, T("Cancel"), p.hover.Over(p.bg), p.text).Key("cancel").OnClick(func() {
				open.Set(false)
			})
			pillButton(nil, T("Download and Export"), p.accent, p.onAccent).Key("download").OnClick(func() {
				d, out := pending.draft, pending.output
				open.Set(false)
				a.beginStageVideoTask(d, out)
			})
		})
	})

	ui.Watch(open.Get, func(shown, _ bool) {
		if !shown && a.stageVideoDownload == pending {
			a.stageVideoDownload = nil
		}
	})
}
