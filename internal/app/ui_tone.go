package app

import (
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// voiceSetting 返回当前音源声明的音色设置；没有就隐藏入口。
func (a *app) voiceSetting() (music.Setting, string, bool) {
	lib := a.library
	if lib == nil || lib.src == nil {
		return music.Setting{}, "", false
	}
	for _, setting := range lib.src.Info().Settings {
		if setting.Key == "tone" && setting.Type == "select" && len(setting.Options) > 0 {
			return setting, lib.src.Setting(setting.Key), true
		}
	}
	return music.Setting{}, "", false
}

func voiceOptionLabel(setting music.Setting, value string) string {
	for _, option := range setting.Options {
		if option.Value == value {
			return option.Label
		}
	}
	return value
}

// changeTone 写入音色后重载当前章：插件按音色分缓存，旧音频不会自动换声。
func (a *app) changeTone(setting music.Setting, value string) {
	lib := a.library
	if lib == nil || value == lib.src.Setting(setting.Key) {
		return
	}
	a.saveSetting(lib, setting.Key, value, func(err error) {
		if err == nil && a.pl != nil && a.pl.Current().Source == lib.id {
			a.pl.Reload()
		}
	})
}

// voiceButton 是播放页的音色抽屉；只在音源声明了音色选项时出现。
func (a *app) voiceButton(c *ui.Context, kind string, color ui.Color, dark, centerAnchor bool) {
	setting, current, ok := a.voiceSetting()
	if !ok {
		return
	}
	button := ui.ButtonBase(c.Key("voice")).Height(28).PaddingX(8).Radius(999).
		Label(setting.Label).Tooltip(voiceOptionLabel(setting, current)).TextColor(color)
	button.Children(func() {
		ui.Text(c, setting.Label).FontSize(11.5).FontWeight(650).SingleLine()
	})
	if button.Clicked() {
		if a.voiceOpen && a.voiceAnchor == kind {
			a.voiceOpen = false
		} else {
			a.voiceOpen, a.voiceAnchor = true, kind
		}
	}
	open := a.voiceOpen && a.voiceAnchor == kind
	wasOpen := open
	ui.PopoverBase(c.Key("voice-popover"), button, &open, func(panel ui.Element) {
		a.voicePopover(c, panel, button, setting, current, dark, centerAnchor)
	})
	if wasOpen && !open {
		a.voiceOpen = false
	}
}

func (a *app) voicePopover(c *ui.Context, panel, anchor ui.Element, setting music.Setting, current string, dark, centerAnchor bool) {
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
	panel.Margin(0, 0, 10, 0).Width(240).Padding(12).Gap(8).Radius(14).
		Background(pop.fill).Border(0.5, pop.edge).
		Shadow(0, 8, 28, -4, ui.RGBA(0, 0, 0, 0.24)).
		TextColor(ink).Label(setting.Label)
	ui.Text(c, setting.Label).FontSize(13).FontWeight(650)
	for _, option := range setting.Options {
		selected := option.Value == current
		row := ui.ButtonBase(c.Key(option.Value)).Height(32).PaddingX(10).Radius(8).Label(option.Label)
		bg, fg := ui.Transparent, muted
		switch {
		case selected:
			bg, fg = a.pal.accent.Alpha(0.16), ink
		case row.Hovered():
			bg, fg = hover, ink
		}
		row.Background(bg).TextColor(fg)
		row.Children(func() {
			ui.Text(c, option.Label).FontSize(12.5).FontWeight(600).Grow(1).SingleLine()
			if selected {
				ui.Icon(c, iconCheck).Size(14, 14).TextColor(a.pal.accent)
			}
		})
		if row.Clicked() {
			a.voiceOpen = false
			a.changeTone(setting, option.Value)
		}
	}
}
