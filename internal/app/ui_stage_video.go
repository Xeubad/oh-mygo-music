package app

import (
	"log"
	"os"

	"github.com/egoist/mygo"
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
	open      bool
	track     music.Track
	style     string
	bg        string
	intensity string
	language  string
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
}

// stageVideoDraftFor 取当前舞台的设置做导出草稿。直接导出（followStage）
// 的语言和强度都跟随舞台，不沿用上次导出面板里的选择。
func (a *app) stageVideoDraftFor(tr music.Track, followStage bool) stageVideoDraft {
	intensity := a.settings.StageIntensity
	if !followStage && (intensity == "" || intensity == "standard") {
		intensity = "lively"
	}
	language := a.settings.StageLanguage
	if !followStage {
		if stored := a.settings.StageVideoLanguage; stored != "" {
			language = stageVideoLanguage(stored)
		}
	}
	return stageVideoDraft{
		open: !followStage, track: tr,
		style:     stageStyleID(a.stageStyleFor(&tr)),
		bg:        a.stageBackgroundFor(&tr),
		intensity: intensity,
		language:  language,
		beats:     a.settings.StageBeatMode == "on",
		lyrics:    true,
		height:    1080,
		targets:   a.uploadTargets(),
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

func (a *app) stageVideoBackgroundButton(c *ui.Context, d *stageVideoDraft) ui.Element {
	bg := d.bg
	if bg == "" {
		bg = "latent"
	}
	return pillButton(c.Key("video-bg"), iconDown, stageBackgroundLabel(bg), a.pal.sidebar, a.pal.text).
		Label(T("Stage background")).
		Menu(func(m *ui.Menu) {
			for _, item := range stageBackgrounds {
				if m.Item(T(item.label)).Radio(item.id == bg).Chosen() {
					d.bg = item.id
				}
			}
		})
}

func (a *app) stageVideoDialog(c *ui.Context) {
	d := &a.stageVideoDraft
	if !d.open {
		return
	}
	w, h := c.Size()
	width := min(816, w-32)
	p := a.pal
	open := d.open
	ui.DialogBase(c.Key("stage-video"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(width).Height(min(620, h-32)).Padding(16, 20).Gap(12).
			Radius(16).Background(p.bg).Border(1, p.hairline).TextColor(p.text)
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, T("Export Stage Video")).FontSize(20).FontWeight(700)
				label := d.track.Name
				if artists := d.track.ArtistNames(); artists != "" {
					label += " · " + artists
				}
				ui.Text(c, label).FontSize(12.5).TextColor(p.muted).SingleLine()
			})
			if iconButton(c.Key("close"), iconX, 18, p.muted, T("Close")).Clicked() {
				open = false
			}
		})
		// 和律动设置用同一个带预览、可折叠分组的样式网格。
		a.stageStyleGrid(c, "video-styles", width, d.style, false, func(id string) {
			d.style = id
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
			a.stageVideoBackgroundButton(c, d)
			ui.Text(c, T("Motion")).FontSize(12.5).TextColor(p.muted)
			for _, option := range []struct{ id, label string }{
				{"gentle", "Gentle"}, {"lively", "Lively"}, {"", "Off"},
			} {
				button := pillButton(c.Key("video-motion-"+option.label), nil, T(option.label), p.sidebar, p.text).
					Label(T(option.label))
				if d.intensity == option.id {
					button.Border(1, p.accent)
				}
				if button.Clicked() {
					d.intensity = option.id
				}
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(12).Wrap().Children(func() {
			// Switch 的 Label 只给辅助技术，视觉文字要自己排。
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, T("Beat effects")).FontSize(12.5).TextColor(p.muted)
				ui.Switch(c.Key("video-beats"), &d.beats)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, T("Lyrics")).FontSize(12.5).TextColor(p.muted)
				ui.Switch(c.Key("video-lyrics"), &d.lyrics)
			})
			language := pillButton(c.Key("video-language"), iconDown, stageVideoLanguageLabel(d.language), p.sidebar, p.text).
				Label(T("Stage Language")).Disabled(!d.lyrics)
			language.Menu(func(m *ui.Menu) {
				for _, option := range stageLanguages {
					item := m.Item(T(option.label)).Radio(stageVideoLanguageID(d.language) == stageVideoLanguageID(option.id))
					if option.id == "translation" {
						item.Subtitle(T("Use original lyrics when a translation is missing"))
					}
					if item.Chosen() {
						d.language = option.id
					}
				}
			})
			ui.Box(c).Grow(1)
			// 画幅先选：竖屏仍按横屏渲染，编码时再补成 9:16。
			for _, option := range []struct {
				portrait bool
				label    string
			}{{false, "Landscape"}, {true, "Portrait"}} {
				label := T(option.label)
				button := pillButton(c.Key("video-frame-"+option.label), nil, label, p.sidebar, p.text).
					Label(label)
				if d.portrait == option.portrait {
					button.Border(1, p.accent)
				}
				if button.Clicked() {
					d.portrait = option.portrait
				}
			}
			for _, option := range []struct {
				height int
				label  string
			}{{1080, "1080p"}, {720, "720p"}} {
				button := pillButton(c.Key("video-size-"+option.label), nil, option.label, p.sidebar, p.text).
					Label(option.label)
				if d.height == option.height {
					button.Border(1, p.accent)
				}
				if button.Clicked() {
					d.height = option.height
				}
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(12).Wrap().Children(func() {
			ui.Text(c, T("Upload to")).FontSize(12.5).TextColor(p.muted)
			for _, platform := range uploadPlatforms {
				id := platform.id
				checked := uploadTargetChosen(d.targets, id)
				if ui.Checkbox(c.Key("video-upload-"+id), &checked, T(platform.name)).Clicked() {
					d.targets = toggleUploadTarget(d.targets, id)
				}
				ui.Text(c, a.uploadAccountStatus(id, a.uploadAccount(id))).FontSize(11.5).TextColor(p.muted)
			}
			ui.Box(c).Grow(1)
			if ui.Button(c.Key("upload-settings"), T("Accounts & Upload")).FontSize(12).Clicked() {
				a.openUploadSettings()
			}
		})
		label, info := T("Export"), T("Save an MP4 locally. You can upload it later from Background Tasks.")
		if len(d.targets) > 0 {
			label, info = T("Continue"), T("Review your posts before exporting.")
			if a.settings.UploadSkipPublicConfirm {
				label, info = T("Export and publish"), Tf("The video will be public on %s straight away.", platformNames(d.targets))
			}
		}
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, info).FontSize(12).TextColor(p.muted).Grow(1).MinWidth(0).MaxLines(2)
			if ui.Button(c.Key("cancel"), T("Cancel")).Clicked() {
				open = false
			}
			if ui.Button(c.Key("start"), label).Clicked() {
				a.beginStageVideoExport(*d)
				open = false
			}
		})
	})
	d.open = open
}

func (a *app) beginStageVideoExport(d stageVideoDraft) {
	a.stageVideoDraft.open = false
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
		language: d.language, beats: d.beats, lyrics: d.lyrics, height: d.height,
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
		language: o.language, beats: o.beats, lyrics: o.lyrics, height: o.height, portrait: o.portrait,
		targets: o.targets, retryTask: job.task}
}

// stageVideoDownloadDialog 在下载编码器前问用户一次，说明大小和来源。
func (a *app) stageVideoDownloadDialog(c *ui.Context) {
	pending := a.stageVideoDownload
	if pending == nil {
		return
	}
	p := a.pal
	open := true
	ui.DialogBase(c.Key("stagevideo-ffmpeg-dialog"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(400).Padding(24).Radius(18).Gap(12).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		ui.Text(c, T("Download the video encoder?")).FontSize(17).FontWeight(700)
		ui.Text(c, T("Exporting a stage video needs ffmpeg (about 80 MB). It is downloaded once and stays on this computer.")).FontSize(13).TextColor(p.muted).LineHeight(1.45)
		ui.Text(c, T("Downloads from a mirror when one answers, and checks the file with SHA-256.")).FontSize(12).TextColor(p.muted).LineHeight(1.4)
		ui.Row(c).Gap(10).Justify(ui.End).Margin(8, 0, 0, 0).Children(func() {
			if pillButton(c.Key("cancel"), nil, T("Cancel"), p.hover.Over(p.bg), p.text).Clicked() {
				a.stageVideoDownload = nil
			}
			if pillButton(c.Key("download"), nil, T("Download and Export"), p.accent, p.onAccent).Clicked() {
				d, out := pending.draft, pending.output
				a.stageVideoDownload = nil
				a.beginStageVideoTask(d, out)
			}
		})
	})
	if !open {
		a.stageVideoDownload = nil
	}
}
