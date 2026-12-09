package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// stageVideoDraft 是导出面板里正在选的值；开始导出前不写回任何全局设置。
type stageVideoDraft struct {
	open      bool
	track     music.Track
	style     string
	bg        string
	intensity string
	beats     bool
	lyrics    bool
	height    int
}

func (a *app) openStageVideoExport(tr music.Track) {
	if a.stageVideo != nil {
		a.toast = T("A stage video is already exporting")
		return
	}
	intensity := a.settings.StageIntensity
	if intensity == "" || intensity == "standard" {
		intensity = "lively"
	}
	a.stageVideoDraft = stageVideoDraft{
		open: true, track: tr,
		style:     stageStyleID(a.stageStyleFor(&tr)),
		bg:        a.stageBackgroundFor(&tr),
		intensity: intensity,
		beats:     a.settings.StageBeatMode == "on",
		lyrics:    true,
		height:    1080,
	}
}

func stageVideoStyleLabel(style string) string {
	for _, candidate := range stageStyles {
		if stageStyleID(candidate.id) == stageStyleID(style) {
			return T(candidate.label)
		}
	}
	return style
}

func (a *app) stageVideoStyleButton(c *ui.Context, d *stageVideoDraft) ui.Element {
	return pillButton(c.Key("video-style"), iconDown, stageVideoStyleLabel(d.style), a.pal.sidebar, a.pal.text).
		Label(T("Stage Style")).
		Menu(func(m *ui.Menu) {
			for _, style := range stageStyles {
				if m.Item(T(style.label)).Radio(stageStyleID(style.id) == stageStyleID(d.style)).Chosen() {
					d.style = stageStyleID(style.id)
				}
			}
		})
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
	w, _ := c.Size()
	p := a.pal
	open := d.open
	ui.DialogBase(c.Key("stage-video"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(min(560, w-40)).Padding(20, 24).Radius(20).Gap(14).
			Background(p.bg).Border(1, p.hairline).TextColor(p.text)
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, T("Export Stage Video")).FontSize(20).FontWeight(700)
				label := d.track.Name
				if artists := d.track.ArtistNames(); artists != "" {
					label += " · " + artists
				}
				ui.Text(c, label).FontSize(12.5).TextColor(p.muted).SingleLine()
			})
			if iconButton(c.Key("close"), iconX, 20, p.muted, T("Close")).Clicked() {
				open = false
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			a.stageVideoStyleButton(c, d)
			a.stageVideoBackgroundButton(c, d)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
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
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			// Switch 的 Label 只给辅助技术，视觉文字要自己排。
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, T("Beat effects")).FontSize(12.5).TextColor(p.muted)
				ui.Switch(c.Key("video-beats"), &d.beats)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, T("Lyrics")).FontSize(12.5).TextColor(p.muted)
				ui.Switch(c.Key("video-lyrics"), &d.lyrics)
			})
			ui.Box(c).Grow(1)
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
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, T("You can keep listening while it exports")).FontSize(11.5).TextColor(p.muted).Grow(1).MinWidth(0).SingleLine()
			if ui.Button(c.Key("cancel"), T("Cancel")).Clicked() {
				open = false
			}
			if ui.Button(c.Key("start"), T("Export")).Clicked() {
				a.beginStageVideoExport(*d)
				open = false
			}
		})
	})
	d.open = open
}

// beginStageVideoExport 先让听众选保存位置，再把任务挂到后台；导出期间
// 主播放器完全不被占用。
func (a *app) beginStageVideoExport(d stageVideoDraft) {
	a.stageVideoDraft.open = false
	output, err := a.pickStageVideoOutput(d.track)
	if err != nil {
		a.toast = T("Could not choose where to save")
		return
	}
	if output == "" {
		return
	}
	a.startStageVideoTask(d, output)
}

func stageVideoOptionsOf(d stageVideoDraft) stageVideoOptions {
	return stageVideoOptions{
		style: d.style, bg: d.bg, intensity: d.intensity,
		beats: d.beats, lyrics: d.lyrics, height: d.height,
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
	task := a.newBackgroundTask(d.track.Name, T("Stage video"))
	task.status = T("Preparing…")
	job, err := startStageVideoFunc(a, d.track, output, stageVideoOptionsOf(d))
	if err != nil {
		task.update(task.generation, backgroundTaskFailed, T("Could not start the export"))
		task.retry = func() { a.startStageVideoTask(d, output) }
		a.toast = T("Could not start the export")
		return
	}
	job.task = task
	task.status = job.status
	task.cancel = func() {
		if task.update(task.generation, backgroundTaskCanceled, T("Canceled")) {
			a.stopStageVideo(job)
		}
	}
	task.actions = []backgroundTaskAction{
		{label: T("Open"), run: func() { _ = mygo.Shell.OpenPath(output) }},
		{label: T("Show in Folder"), run: func() { showDownloadedFile(output) }},
	}
}

func (a *app) updateStageVideoTask(job *stageVideoJob) {
	if job.task == nil || job.task.state != backgroundTaskRunning {
		return
	}
	if job.recordErr != nil {
		job.task.update(job.task.generation, backgroundTaskFailed, T("Could not export the video"))
		job.task.retry = func() { a.restartStageVideo(job) }
		return
	}
	if job.recordDone == nil {
		job.task.update(job.task.generation, backgroundTaskSucceeded, T("Video exported"))
		return
	}
	job.task.status = job.status
}

func (a *app) restartStageVideo(job *stageVideoJob) {
	d := stageVideoDraft{
		track: job.track, style: job.options.style, bg: job.options.bg,
		intensity: job.options.intensity, beats: job.options.beats,
		lyrics: job.options.lyrics, height: job.options.height,
	}
	a.startStageVideoTask(d, job.outputPath)
}
