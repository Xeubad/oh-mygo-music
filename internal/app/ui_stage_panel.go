package app

import (
	"embed"
	"encoding/json"
	"image/jpeg"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// 用 TestFoliaEmbeddedFrames 的自写歌词样例截取静帧，打开面板时不用并行启动各个渲染器。
//
//go:embed stagepreviews/*.jpg stagepreviews/motion/*.jpg
var stagePreviewFiles embed.FS

var stagePreviews = sync.OnceValue(func() map[string]*ui.Bitmap {
	previews := make(map[string]*ui.Bitmap, len(stageStyles))
	for _, style := range stageStyles {
		id := style.id
		if id == "" {
			id = "classic"
		}
		// 模组样式的 ID 带冒号（mod:<目录>:<名字>），文件名里换成短横线。
		file, err := stagePreviewFiles.Open("stagepreviews/" + strings.ReplaceAll(id, ":", "-") + ".jpg")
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

const (
	stagePreviewDelay = 280 * time.Millisecond
	stagePreviewFPS   = 12
	stagePreviewTileW = 160
	stagePreviewTileH = 90
)

type stagePreviewMotion struct {
	candidate string
	from      time.Time
	strip     *ui.Bitmap
	src       ui.Rect
}

// 播放原舞台样例的帧图，只解码当前候选；整个面板最多保留一张动态预览。
func (m *stagePreviewMotion) frame(c *ui.Context, candidate string) {
	if c.Preferences().ReduceMotion || c.WindowHidden() {
		candidate = ""
	}
	if candidate != m.candidate {
		*m = stagePreviewMotion{candidate: candidate, from: c.Now().Add(stagePreviewDelay)}
	}
	if candidate == "" {
		return
	}
	if remain := m.from.Sub(c.Now()); remain > 0 {
		c.After(remain)
		return
	}
	if m.strip == nil {
		// 模组样式的 ID 带冒号，和静帧一样换成短横线再找文件。
		file, err := stagePreviewFiles.Open("stagepreviews/motion/" + strings.ReplaceAll(candidate, ":", "-") + ".jpg")
		if err != nil {
			return
		}
		img, err := jpeg.Decode(file)
		file.Close()
		if err != nil || img.Bounds().Dx() != stagePreviewTileW || img.Bounds().Dy()%stagePreviewTileH != 0 {
			return
		}
		m.strip = ui.NewBitmap(img)
	}
	_, h := m.strip.Size()
	frameStep := time.Second / stagePreviewFPS
	frame := min(int(c.Now().Sub(m.from)/frameStep), h/stagePreviewTileH-1)
	if frame < h/stagePreviewTileH-1 {
		c.After(m.from.Add(time.Duration(frame+1) * frameStep).Sub(c.Now()))
	}
	m.src = ui.Rect{Y: float32(frame * stagePreviewTileH), W: stagePreviewTileW, H: stagePreviewTileH}
}

func (a *app) saveStageDisplay() {
	if err := a.settings.save(); err != nil {
		a.toast = T("Could not save display preferences")
	}
}

func (a *app) stagePanel(c *ui.Context) {
	if !a.stagePanelOpen {
		a.stagePreview = stagePreviewMotion{}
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
		// 鼠标停在一张卡上时按 Tab，预览应跟随键盘；再次移动鼠标即可接回。
		type previewInput struct {
			x, y     float32
			keyboard bool
		}
		input := ui.Local(panel, "preview-input", func() previewInput { return previewInput{} })
		x, y, _ := backdrop.PointerPosition()
		if x != input.x || y != input.y {
			input.x, input.y, input.keyboard = x, y, false
		}
		panel.ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind == ui.InputKeyDown {
				input.keyboard = true
			}
		})
		ui.Row(c.Key("header")).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("Stage Style")).Grow(1).FontSize(20).FontWeight(700)
			if iconButton(c.Key("close"), iconX, 18, p.muted, T("Close")).AutoFocus().Clicked() {
				a.stagePanelOpen = false
			}
		})
		a.stageStyleGrid(c, "stage-styles", width, a.stageStyleFor(a.pl.Current()), input.keyboard, func(id string) {
			a.saveStageChoice(id, "")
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
			pillButton(c.Key("colors"), iconDown, T("Song Colors"), p.sidebar, p.text).Label(T("Song Colors")),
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
	if a.stageWeb.ready {
		a.stageQuickTuning(c)
	}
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
	// 随机开关不需要 AI 连接；手动生成配色仍取决于 AI 配置。
	ui.Row(c.Key("auto-options")).Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Box(c).Grow(1)
		if ui.Switch(c.Key("stage-random"), &a.settings.StageRandom).Label(T("Random stage")).Changed() {
			a.saveStageDisplay()
		}
		ui.Text(c, T("Random stage")).FontSize(12).TextColor(p.text)
		if a.songStagePalette(a.stageSong(a.pl.Current())).Locked {
			if pillButton(c.Key("reset-song-stage"), nil, T("Reset this song's stage"), p.sidebar, p.text).Clicked() {
				a.resetStageChoice()
			}
		}
	})

	if a.settings.StageRandom {
		ui.Text(c, T("Unset styles and backgrounds vary by song.")).FontSize(11).TextColor(p.muted)
	}
}

// 这里改的是主题本身的参数，和网页高级设置共用同一份保存值。
func (a *app) stageQuickTuning(c *ui.Context) {
	style := a.stageStyleFor(a.pl.Current())
	var tuning map[string]json.RawMessage
	_ = json.Unmarshal(a.settings.StageTunings[style], &tuning)
	if tuning == nil {
		tuning = make(map[string]json.RawMessage)
	}
	var key, caption string
	var value json.RawMessage
	switch style {
	case "fume":
		key, caption, value = "cameraTrackingMode", "Camera: Smooth", json.RawMessage(`"stepped"`)
		if string(tuning[key]) == `"stepped"` {
			caption, value = "Camera: Stepped", json.RawMessage(`"smooth"`)
		}
	case "partita":
		key, caption, value = "showGuideLines", "Guide lines: On", json.RawMessage(`false`)
		if string(tuning[key]) == "false" {
			caption, value = "Guide lines: Off", json.RawMessage(`true`)
		}
	default:
		return
	}
	p := a.pal
	if pillButton(c.Key("stage-quick-tuning"), nil, T(caption), p.sidebar, p.text).Clicked() {
		tuning[key] = value
		if encoded, err := json.Marshal(tuning); err == nil {
			a.saveStageTuning(style, encoded)
		}
	}
}

// stageStyleGrid 画出带预览和分组的样式选择，舞台设置和导出面板共用。
func (a *app) stageStyleGrid(c *ui.Context, key string, width float32, selected string, keyboard bool, onPick func(string)) {
	p := a.pal
	cols := 1
	if width >= 584 {
		cols = 2
	}
	previews := stagePreviews()
	var hovered, focused string
	ui.Scroll(c.Key(key)).Grow(1).Basis(0).MinHeight(0).Gap(8).Padding(1, 5, 1, 1).Children(func() {
		// 按表现方式分节：组标题可折叠，收起后只留这一行。
		for gi, group := range stageStyleGroups {
			var styles []struct{ id, label, group string }
			for _, style := range stageStyles {
				if style.group == group.id {
					styles = append(styles, style)
				}
			}
			if len(styles) == 0 {
				continue
			}
			// 组里有当前选中的样式时标题用正文色，收起后也能看出选在哪组。
			title := p.muted
			for _, style := range styles {
				if stageStyleID(style.id) == stageStyleID(selected) {
					title = p.text
				}
			}
			header := ui.ButtonBase(c.Key("stage-group-" + group.id)).Height(24).Gap(4).Padding(0).
				AlignItems(ui.Center).Label(T(group.label)).AlignSelf(ui.Start)
			header.Children(func() {
				icon := iconDown
				if a.stageCollapsed[group.id] {
					icon = iconForward
				}
				ui.Icon(c, icon).Size(12, 12).TextColor(p.muted)
				ui.Text(c, T(group.label)).FontSize(12).FontWeight(600).TextColor(title)
			})
			if header.Clicked() {
				if a.stageCollapsed == nil {
					a.stageCollapsed = make(map[string]bool)
				}
				a.stageCollapsed[group.id] = !a.stageCollapsed[group.id]
			}
			if a.stageCollapsed[group.id] {
				continue
			}
			for first := 0; first < len(styles); first += cols {
				ui.Row(c.Key(gi*1000 + first)).Gap(8).Children(func() {
					for _, style := range styles[first:min(first+cols, len(styles))] {
						picked := stageStyleID(style.id) == stageStyleID(selected)
						fill, edge := p.sidebar, p.hairline
						if picked {
							fill, edge = p.accent.Alpha(.09), p.accent.Alpha(.75)
						}
						card := ui.ButtonBase(c.Key(style.id)).Grow(1).Basis(0).MinWidth(0).Height(68).
							Gap(12).Padding(5, 12, 5, 5).Radius(9).AlignItems(ui.Center).Label(T(style.label)).Selected(picked)
						id := stageStyleID(style.id)
						if card.Hovered() {
							hovered = id
						}
						if card.FocusVisible() {
							focused = id
						}
						if !picked && (hovered == id || focused == id) {
							fill = p.hover
						}
						card.Background(fill).Border(1, edge).Children(func() {
							// 模组样式没有预置静帧，不占预览位，名字直接靠左排。
							if bmp := previews[style.id]; bmp != nil {
								preview := ui.Box(c.Key("preview")).Size(104, 56).Shrink(0).Clip().Radius(5).PassThrough()
								preview.Children(func() { ui.Image(c, bmp).Fill().Fit(ui.Cover) })
								preview.DrawOver(func(p *ui.Painter, dst ui.Rect) {
									if strip := a.stagePreview.strip; strip != nil && a.stagePreview.candidate == id {
										p.Clip(dst, 5, func() { p.ImageRegion(strip, a.stagePreview.src, dst, ui.ImageOptions{}) })
									}
								})
								ui.Text(c, T(style.label)).Grow(1).MinWidth(0).FontSize(14).FontWeight(650).TextColor(p.text).SingleLine()
							} else {
								ui.Text(c, T(style.label)).Grow(1).MinWidth(0).Margin(10, 0, 0, 0).FontSize(14).FontWeight(650).TextColor(p.text).SingleLine()
							}
							if picked {
								ui.Icon(c, iconCheck).Size(16, 16).Shrink(0).TextColor(p.accent)
							}
						})
						if card.Clicked() {
							onPick(stageStyleID(style.id))
						}
					}
					if cols == 2 && first+1 == len(styles) {
						ui.Box(c).Grow(1).Basis(0)
					}
				})
			}
		}
	})
	candidate := hovered
	if keyboard {
		candidate = focused
	}
	a.stagePreview.frame(c, candidate)
}
