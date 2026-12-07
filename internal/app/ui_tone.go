package app

import (
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// toneKey 是音色设置的键：播放某本书时按书记，换书不会互相覆盖。
func toneKey(showID string) string {
	if showID == "" {
		return "tone"
	}
	return "tone:" + showID
}

// playingShowID 是当前播放章节所属的书；歌曲或没在播时为空。
func (a *app) playingShowID() string {
	if a.pl == nil {
		return ""
	}
	if tr := a.pl.Current(); tr != nil {
		return tr.ShowID
	}
	return ""
}

// voiceSetting 返回当前音源声明的音色设置，以及这本书生效的值和它的键。
func (a *app) voiceSetting() (music.Setting, string, string, bool) {
	lib := a.library
	if lib == nil || lib.src == nil {
		return music.Setting{}, "", "", false
	}
	for _, setting := range lib.src.Info().Settings {
		if setting.Key != "tone" || setting.Type != "select" || len(setting.Options) == 0 {
			continue
		}
		key := toneKey(a.playingShowID())
		current := lib.src.Setting(key)
		// 这本书还没单独选过，就显示全局默认，和真正会用的音色一致。
		if current == "" {
			current = lib.src.Setting("tone")
		}
		// "auto" 是书级「跟随默认」的哨兵值，界面上对应空值（自动）。
		if current == "auto" {
			current = ""
		}
		return setting, current, key, true
	}
	return music.Setting{}, "", "", false
}

func voiceOptionLabel(setting music.Setting, value string) string {
	for _, option := range setting.Options {
		if option.Value == value {
			return option.Label
		}
	}
	return value
}

// voiceButtonLabel 是按钮上显示的当前音色；没匹配上时才退回设置名，
// 不能永远显示「默认音色」，否则换过的声音看不出来。
func voiceButtonLabel(setting music.Setting, current string) string {
	for _, option := range setting.Options {
		if option.Value == current {
			return option.Label
		}
	}
	return setting.Label
}

// changeTone 写入这本书的音色后重载当前章：插件按音色分缓存，旧音频不会自动换声。
func (a *app) changeTone(setting music.Setting, key, value string) {
	lib := a.library
	if lib == nil {
		return
	}
	stored := value
	if stored == "" {
		// 书级「自动」要压过全局非默认值，用哨兵值表示明确选择。
		stored = "auto"
	}
	if stored == lib.src.Setting(key) {
		return
	}
	a.saveSetting(lib, key, stored, func(err error) {
		if err == nil && a.pl != nil && a.pl.Current().Source == lib.id {
			a.pl.Reload()
		}
	})
}

// voiceButton 是播放页的音色抽屉；只在音源声明了音色选项时出现。
func (a *app) voiceButton(c *ui.Context, kind string, color ui.Color, dark, centerAnchor bool) {
	setting, current, key, ok := a.voiceSetting()
	if !ok {
		return
	}
	// 按钮直接写当前音色，选完立刻能看见换了什么。
	currentLabel := voiceButtonLabel(setting, current)
	button := ui.ButtonBase(c.Key("voice")).Height(28).PaddingX(8).Radius(999).
		Label(currentLabel).Tooltip(setting.Label).TextColor(color)
	button.Children(func() {
		ui.Text(c, currentLabel).FontSize(11.5).FontWeight(650).SingleLine()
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
		a.voicePopover(c, panel, button, setting, current, key, dark, centerAnchor)
	})
	if wasOpen && !open {
		a.voiceOpen = false
	}
}

func (a *app) voicePopover(c *ui.Context, panel, anchor ui.Element, setting music.Setting, current, key string, dark, centerAnchor bool) {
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
			a.changeTone(setting, key, option.Value)
		}
	}
}
