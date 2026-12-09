package app

import (
	"log"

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
	language  string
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
	// 上次导出选的语言优先；没有记录时跟随当前律动设置。
	language := a.settings.StageLanguage
	if stored := a.settings.StageVideoLanguage; stored != "" {
		language = stageVideoLanguage(stored)
	}
	a.stageVideoDraft = stageVideoDraft{
		open: true, track: tr,
		style:     stageStyleID(a.stageStyleFor(&tr)),
		bg:        a.stageBackgroundFor(&tr),
		intensity: intensity,
		language:  language,
		beats:     a.settings.StageBeatMode == "on",
		lyrics:    true,
		height:    1080,
	}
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
		intensity: job.options.intensity, language: job.options.language,
		beats: job.options.beats, lyrics: job.options.lyrics, height: job.options.height,
	}
	a.startStageVideoTask(d, job.outputPath)
}
