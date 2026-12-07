package app

import (
	"math"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

// playbackSpeeds 是播客/有声书常用的变速档位；宿主播放器支持 0.5–3。
var playbackSpeeds = []float64{0.75, 1, 1.25, 1.5, 1.75, 2, 2.5, 3}

func speedText(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64) + "×"
}

func (a *app) currentSpeed() float64 {
	if a.pl == nil {
		return 1
	}
	return a.pl.Speed()
}

// setPlaybackSpeed 保存倍率并让播放器从当前位置重建解码器；不改动队列。
func (a *app) setPlaybackSpeed(v float64) {
	v = min(3, max(0.5, v))
	if a.settings.PlaybackSpeed == v {
		return
	}
	a.settings.PlaybackSpeed = v
	if err := a.settings.save(); err != nil {
		a.toast = err.Error()
	}
	if a.pl != nil {
		a.pl.SetSpeed(v)
	}
}

// speedButton 是播放页和底栏的倍率入口，弹层里点一下立刻生效。
func (a *app) speedButton(c *ui.Context, kind string, color ui.Color, dark, centerAnchor bool) {
	speed := a.currentSpeed()
	active := math.Abs(speed-1) > 0.001
	var button ui.Element
	if !active {
		button = ui.ButtonBase(c.Key("speed")).Height(28).PaddingX(8).Radius(999).
			Label(T("Playback speed")).Tooltip(T("Playback speed")).TextColor(color)
	} else {
		button = ui.ButtonBase(c.Key("speed")).Height(28).PaddingX(8).Radius(999).
			Label(T("Playback speed")).Tooltip(speedText(speed)).TextColor(a.pal.accent)
		bg := a.pal.accent.Alpha(0.14)
		if button.Hovered() {
			bg = a.pal.accent.Alpha(0.22)
		}
		button.Background(button.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	}
	button.Children(func() {
		ui.Text(c, speedText(speed)).FontSize(11.5).FontWeight(650).FontFeatures("tnum").SingleLine()
	})
	if button.Clicked() {
		if a.speedOpen && a.speedAnchor == kind {
			a.speedOpen = false
		} else {
			a.speedOpen, a.speedAnchor = true, kind
		}
	}
	open := a.speedOpen && a.speedAnchor == kind
	wasOpen := open
	ui.PopoverBase(c.Key("speed-popover"), button, &open, func(panel ui.Element) {
		a.speedPopover(c, panel, button, dark, centerAnchor)
	})
	if wasOpen && !open {
		a.speedOpen = false
	}
}

func (a *app) speedPopover(c *ui.Context, panel, anchor ui.Element, dark, centerAnchor bool) {
	pop := popoverColors(dark)
	ink, muted, hover := a.pal.text, a.pal.muted, a.pal.hover
	if dark && !a.pal.dark {
		ink = ui.Hex("#f5f5f7")
		muted = ui.RGBA(235, 235, 245, 0.56)
		hover = ui.RGBA(255, 255, 255, 0.08)
	}
	if centerAnchor {
		panel.AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom)
	} else {
		panel.AttachTo(anchor, ui.AnchorTopEnd, ui.AnchorBottomEnd)
	}
	panel.Margin(0, 0, 10, 0).Width(248).Padding(12).Gap(10).Radius(14).
		Background(pop.fill).Border(0.5, pop.edge).
		Shadow(0, 8, 28, -4, ui.RGBA(0, 0, 0, 0.24)).
		TextColor(ink).Label(T("Playback speed"))

	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, T("Playback speed")).FontSize(13).FontWeight(650).Grow(1)
		ui.Text(c, speedText(a.currentSpeed())).FontSize(12).FontWeight(650).FontFeatures("tnum").TextColor(a.pal.accent)
	})
	current := a.currentSpeed()
	ui.Row(c).Wrap().Gap(6).Children(func() {
		for _, v := range playbackSpeeds {
			selected := math.Abs(v-current) < 0.001
			btn := ui.ButtonBase(c.Key(v)).Height(30).PaddingX(12).Radius(8).Label(speedText(v))
			bg, fg := ui.Transparent, muted
			switch {
			case selected:
				bg, fg = a.pal.accent, a.pal.onAccent
			case btn.Hovered():
				bg, fg = hover, ink
			}
			btn.Background(bg).TextColor(fg).Children(func() {
				ui.Text(c, speedText(v)).FontSize(12.5).FontWeight(600).SingleLine()
			})
			if btn.Clicked() {
				a.setPlaybackSpeed(v)
				a.speedOpen = false
			}
		}
	})
}
