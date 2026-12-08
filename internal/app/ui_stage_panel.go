package app

import (
	"embed"
	"image/jpeg"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// 用 TestFoliaEmbeddedFrames 的自写歌词样例截取静帧，打开面板时不用并行启动各个渲染器。
//
//go:embed stagepreviews/*.jpg
var stagePreviewFiles embed.FS

var stagePreviews = sync.OnceValue(func() map[string]*ui.Bitmap {
	previews := make(map[string]*ui.Bitmap, len(stageStyles))
	for _, style := range stageStyles {
		id := style.id
		if id == "" {
			id = "classic"
		}
		file, err := stagePreviewFiles.Open("stagepreviews/" + id + ".jpg")
		if err != nil {
			continue
		}
		img, err := jpeg.Decode(file)
		file.Close()
		if err == nil {
			previews[style.id] = ui.NewBitmap(img)
		}
	}
	return previews
})

func (a *app) saveStageDisplay() {
	if err := a.settings.save(); err != nil {
		a.toast = T("Could not save display preferences")
	}
}

func (a *app) stagePanel(c *ui.Context) {
	if !a.stagePanelOpen {
		return
	}
	if !a.nowPlaying || a.npPane != paneStage || a.pl.Current() == nil {
		a.stagePanelOpen = false
		return
	}
	w, h := c.Size()
	width := min(816, w-32)
	p := a.pal
	ui.DialogBase(c.Key("stage-panel"), &a.stagePanelOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .38))
		panel.Label(T("Stage Style")).Width(width).Height(min(582, h-32)).Padding(16, 20).Gap(12).
			Radius(16).Background(p.bg).Border(1, p.hairline).TextColor(p.text)
		ui.Row(c.Key("header")).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("Stage Style")).Grow(1).FontSize(20).FontWeight(700)
			if iconButton(c.Key("close"), iconX, 18, p.muted, T("Close")).AutoFocus().Clicked() {
				a.stagePanelOpen = false
			}
		})
		cols := 1
		if width >= 584 {
			cols = 2
		}
		selected := stageStyleChoice(a.stageStyleFor(a.pl.Current()))
		previews := stagePreviews()
		ui.Scroll(c.Key("stage-styles")).Grow(1).Basis(0).MinHeight(0).Gap(8).Padding(1, 5, 1, 1).Children(func() {
			for first := 0; first < len(stageStyles); first += cols {
				ui.Row(c.Key(first)).Gap(8).Children(func() {
					for _, style := range stageStyles[first:min(first+cols, len(stageStyles))] {
						picked := style.id == selected.id
						fill, edge := p.sidebar, p.hairline
						if picked {
							fill, edge = p.accent.Alpha(.09), p.accent.Alpha(.75)
						}
						card := ui.ButtonBase(c.Key(style.id)).Grow(1).Basis(0).MinWidth(0).Height(68).
							Gap(12).Padding(5, 12, 5, 5).Radius(9).AlignItems(ui.Center).Label(T(style.label)).Selected(picked)
						if !picked && (card.Hovered() || card.Focused()) {
							fill = p.hover
						}
						card.Background(fill).Border(1, edge).Children(func() {
							preview := ui.Box(c.Key("preview")).Size(104, 56).Shrink(0).Clip().Radius(5).PassThrough()
							if bmp := previews[style.id]; bmp != nil {
								preview.Children(func() { ui.Image(c, bmp).Fill().Fit(ui.Cover) })
							}
							ui.Text(c, T(style.label)).Grow(1).MinWidth(0).FontSize(14).FontWeight(650).TextColor(p.text).SingleLine()
							if picked {
								ui.Icon(c, iconCheck).Size(16, 16).Shrink(0).TextColor(p.accent)
							}
						})
						if card.Clicked() && !picked {
							a.settings.StageStyle = style.id
							// 手动改样式即锁定这首歌：AI 结果保留，但不再自动覆盖。
							a.lockStageConfig(a.stageSong(a.pl.Current()))
							a.saveStageDisplay()
						}
					}
					if cols == 2 && first+1 == len(stageStyles) {
						ui.Box(c).Grow(1).Basis(0)
					}
				})
			}
		})
		a.stagePanelOptions(c)
	})
}

func (a *app) stagePanelOptions(c *ui.Context) {
	p := a.pal
	ui.Row(c.Key("stage-settings")).Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
		a.stageControlMenu(
			pillButton(c.Key("background"), iconDown, T("Stage background"), p.sidebar, p.text).Label(T("Stage background")),
			func(menu *ui.Menu) { a.stageBackgroundMenu(c, menu) })
		a.stageControlMenu(
			pillButton(c.Key("colors"), iconDown, T("AI Stage"), p.sidebar, p.text).Label(T("AI Stage")),
			a.stagePaletteMenu)
		a.stageControlMenu(
			pillButton(c.Key("beats"), iconDown, T("Beat effects"), p.sidebar, p.text).Label(T("Beat effects")),
			a.stageBeatMenu)
		if a.stageWeb.failed {
			if pillButton(c.Key("retry"), nil, T("Retry full lyric stage"), p.sidebar, p.text).
				Label(T("Retry full lyric stage")).Clicked() {
				a.stageWeb.failed = false
			}
		} else if pillButton(c.Key("details"), nil, T("Style settings"), p.sidebar, p.text).
			Label(T("Style settings")).Disabled(!a.stageWeb.ready).Clicked() {
			a.stagePanelOpen = false
			a.stageWeb.settingsOpen = true
		}
	})
	ui.Row(c.Key("motion-options")).Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, T("Motion Intensity")).FontSize(12).TextColor(p.muted).Margin(0, 6, 0, 0)
		for _, option := range stageIntensities {
			id := a.settings.StageIntensity
			picked := id == option.id || id == "" && option.id == "standard"
			fill, fg := p.sidebar, p.text
			if picked {
				fill, fg = p.accent, p.onAccent
			}
			if pillButton(c.Key(option.id), nil, T(option.label), fill, fg).
				Label(T(option.label)).Selected(picked).Clicked() && !picked {
				a.settings.StageIntensity = option.id
				a.saveStageDisplay()
			}
		}
		// 火花由原生歌词绘制，完整网页舞台使用各主题自己的动效。
		if !a.stageWeb.ready {
			ui.Box(c).Grow(1)
			if ui.Switch(c.Key("sparks"), &a.settings.StageSparks).Label(T("Sparks")).Changed() {
				a.saveStageDisplay()
			}
			ui.Text(c, T("Sparks")).FontSize(12).TextColor(p.text)
		}
	})
	// 只有配置了 AI 连接才提供自动配置开关；关掉不影响已生成的结果。
	if strings.TrimSpace(a.settings.AIBaseURL) != "" && strings.TrimSpace(a.settings.AIModel) != "" {
		ui.Row(c.Key("auto-options")).Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Box(c).Grow(1)
			if ui.Switch(c.Key("stage-auto"), &a.settings.StageAutoConfig).Label(T("AI auto stage")).Changed() {
				a.saveStageDisplay()
			}
			ui.Text(c, T("AI auto stage")).FontSize(12).TextColor(p.text)
		})
		ui.Text(c, T("Uses your model per song and preloads 10 songs when you open Up Next, which may incur charges.")).
			FontSize(11).TextColor(p.muted)
	}
}
