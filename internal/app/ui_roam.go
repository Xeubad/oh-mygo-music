package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// roamState 是聚合漫游页上的选择：每个来源用哪个站点、每轮取几首，以及取数与混排的临时状态。
// 播放仍由播放器的电台队列承担，这里只保存页面配置和展示状态。
type roamState struct {
	picks    map[string]string // 来源 -> 站点 ID；有值即参与
	weights  map[string]int    // 每个来源每轮取几首，1–3
	closed   map[string]bool   // 用户主动关掉的来源，站点晚到也不自动补回
	config   bool              // 来源配置弹层打开
	starting bool              // 正在等第一批推荐
	started  bool              // 首批已开播
	epoch    uint64            // 本轮启动，丢弃上一轮迟到的回包
	buf      map[string][]music.Track // 各来源尚未用完的批次
	seen     map[string]bool          // 已入队的曲目键，避免续取重复
	errs     map[string]string        // 各来源最近一次失败，只影响该行
}

// roamSources 是能提供站点续流的已启用来源。
func (a *app) roamSources() []*library {
	var out []*library
	for _, lib := range a.libs {
		if lib.can("stations") && lib.can("stationNext") {
			out = append(out, lib)
		}
	}
	return out
}

// ensureRoam 给还没选过的来源选第一个站点、权重 1；站点异步加载完后也能自动补上。
// 用户主动关掉的来源记在 closed 里，不再补默认值。选择跨重启保留。
func (a *app) ensureRoam() {
	st := &a.roam
	if st.picks == nil {
		st.picks = map[string]string{}
		for id, pick := range a.settings.RoamPicks {
			st.picks[id] = pick
		}
	}
	if st.weights == nil {
		st.weights = map[string]int{}
		for id, weight := range a.settings.RoamWeights {
			st.weights[id] = weight
		}
	}
	if st.closed == nil {
		st.closed = map[string]bool{}
		for id, closed := range a.settings.RoamClosed {
			st.closed[id] = closed
		}
	}
	changed := false
	for _, lib := range a.roamSources() {
		if st.closed[lib.id] {
			continue
		}
		if _, ok := st.weights[lib.id]; !ok {
			st.weights[lib.id] = 1
			changed = true
		}
		if _, ok := st.picks[lib.id]; !ok && len(lib.stations) > 0 {
			st.picks[lib.id] = lib.stations[0].ID
			changed = true
		}
	}
	if changed {
		a.saveRoamConfig()
	}
}

// saveRoamConfig 把来源选择写回设置，重启后接着用同一套来源。
func (a *app) saveRoamConfig() {
	a.settings.RoamPicks = a.roam.picks
	a.settings.RoamWeights = a.roam.weights
	a.settings.RoamClosed = a.roam.closed
	a.settings.save()
}

// roamSelected 是参与漫游的来源，按侧栏顺序。
func (a *app) roamSelected() []*library {
	var out []*library
	for _, lib := range a.roamSources() {
		if a.roam.picks[lib.id] != "" {
			out = append(out, lib)
		}
	}
	return out
}

// roamStationName 是这一行当前选中的站点名，未选或站点还没加载时为空。
func (a *app) roamStationName(lib *library) string {
	id := a.roam.picks[lib.id]
	for _, st := range lib.stations {
		if st.ID == id {
			return st.Name
		}
	}
	return ""
}

// roamSummary 把已选组合读成一行，如“网易云音乐 · 私人漫游 · QQ 音乐 · 随心听（较多）”。
func (a *app) roamSummary() string {
	var parts []string
	for _, lib := range a.roamSelected() {
		name := a.roamStationName(lib)
		if name == "" {
			name = T("Choose Station")
		}
		weight := a.roam.weights[lib.id]
		if weight > 1 {
			name += "（" + roamWeightLabel(weight) + "）"
		}
		parts = append(parts, lib.name()+" · "+name)
	}
	if len(parts) == 0 {
		return T("No sources selected yet")
	}
	return strings.Join(parts, " · ")
}

// roamWeightLabel 是权重档位的文字，和 myMusic 一样用“普通/较多/更多”。
func roamWeightLabel(weight int) string {
	switch {
	case weight >= 3:
		return T("Most often")
	case weight == 2:
		return T("More often")
	default:
		return T("Normal")
	}
}

// roamStatus 是卡片标题下的一句话状态。
func (a *app) roamStatus() string {
	switch {
	case a.roam.starting:
		return T("Getting recommendations…")
	case a.roamLive():
		return T("Roaming")
	case len(a.roamSelected()) == 0:
		return T("No sources selected yet")
	default:
		return T("Sources play in turn, one after another")
	}
}

// roamPage 是聚合漫游页：顶部状态卡，漫游中再显示当前歌曲，下方是各平台自己的漫游入口。
func (a *app) roamPage(c *ui.Context) {
	a.ensureRoam()
	for _, lib := range a.roamSources() {
		a.loadStations(lib)
	}
	a.scrollPage(c, func() {
		a.heading(c, T("Mixed Radio"), T("Blend your sources into one endless station"))
		a.roamCard(c)
		if a.roamLive() {
			a.roamNowPlaying(c)
		}
		a.roamPlatforms(c)
	})
}

// roamCard 是顶部状态卡：状态、来源摘要、开始/查看播放与调整来源、错误与重试。
func (a *app) roamCard(c *ui.Context) {
	p := a.pal
	ui.Column(c.Key("roam-card")).Padding(22).Gap(12).Radius(24).
		Background(p.accent.Alpha(0.10)).Border(1, p.accent.Alpha(0.18)).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Icon(c, iconRadio).Size(30, 30).TextColor(p.accent)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, T("Mixed Radio")).FontSize(21).FontWeight(800).LetterSpacing(-0.3)
				ui.Text(c, a.roamStatus()).FontSize(13).TextColor(p.muted).SingleLine()
			})
			if a.roamLive() {
				b := ui.ButtonBase(c.Key("roam-refresh")).Height(32).PaddingX(12).Gap(6).Radius(999).
					Background(p.hover).Label(T("Refresh"))
				b.Children(func() {
					ui.Icon(c, iconRefresh).Size(14, 14).TextColor(p.text)
					ui.Text(c, T("Refresh")).FontSize(12.5).TextColor(p.text)
				})
				if b.Clicked() {
					a.refreshRoam()
				}
			}
		})
		ui.Text(c, a.roamSummary()).FontSize(13).TextColor(p.text)
		ui.Row(c).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
			label := T("Start Roaming")
			switch {
			case a.roam.starting:
				label = T("Getting ready…")
			case a.roamLive():
				label = T("View Playing")
			case len(a.roamSelected()) == 0:
				label = T("Choose Sources")
			}
			if pillButton(c.Key("roam-start"), iconPlay, label, p.accent, p.onAccent).Clicked() {
				switch {
				case a.roam.starting:
					// 第一批还在路上，再点没有意义。
				case a.roamLive():
					a.nowPlaying = true
				case len(a.roamSelected()) == 0:
					a.roam.config = true
				default:
					a.startRoam()
				}
			}
			configure := ui.ButtonBase(c.Key("roam-configure")).Height(36).PaddingX(16).Gap(6).Radius(999).
				AlignItems(ui.Center).Border(1, p.hairline).Label(T("Configure Sources"))
			configure.Children(func() {
				ui.Text(c, T("Configure Sources")).FontSize(13).TextColor(p.text)
			})
			if configure.Clicked() {
				a.roam.config = true
			}
		})
		if note := a.roamErrorNote(); note != "" {
			ui.Text(c, note).FontSize(12).TextColor(amber(p)).MaxLines(4)
			retry := ui.ButtonBase(c.Key("roam-retry")).Height(28).PaddingX(10).Radius(7).
				AlignSelf(ui.Start).Label(T("Retry"))
			retry.Children(func() { ui.Text(c, T("Retry")).FontSize(12).TextColor(p.accent) })
			if retry.Clicked() {
				a.retryRoam()
			}
		}
	})
}

// amber 是来源错误提示的颜色，浅色下深些，深色下亮些。
func amber(p palette) ui.Color {
	if p.dark {
		return ui.RGB(230, 176, 96)
	}
	return ui.RGB(150, 100, 20)
}

// roamErrorNote 把各来源的错误合成一段，格式与 myMusic 一致：来源：错误。
func (a *app) roamErrorNote() string {
	var lines []string
	for _, lib := range a.roamSources() {
		if msg := a.roam.errs[lib.id]; msg != "" {
			lines = append(lines, lib.name()+"："+msg)
		}
	}
	return strings.Join(lines, "\n")
}

// roamNowPlaying 是漫游中的当前歌曲条：封面、歌名、歌手和播放控制。
func (a *app) roamNowPlaying(c *ui.Context) {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	p := a.pal
	ui.Row(c.Key("roam-now")).Height(64).Margin(0, 12, 0, 0).PaddingX(12).Gap(12).Radius(14).
		AlignItems(ui.Center).Background(p.hover).Children(func() {
		cover := ui.Box(c.Key("roam-now-cover")).Size(44, 44).Shrink(0).Radius(8).Background(p.press)
		cover.Children(func() { a.coverFill(c, tr.Album.ImageURL, 160, 8) })
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, tr.Name).FontSize(13.5).FontWeight(600).SingleLine()
			ui.Text(c, tr.ArtistNames()).FontSize(12).TextColor(p.muted).SingleLine()
		})
		play := ui.ButtonBase(c.Key("roam-now-play")).Size(36, 36).Center().Radius(999).
			Background(p.accent).Label(T("Play/Pause"))
		play.Children(func() { playPause(c, play, a.pl.Playing(), 16) })
		if play.Clicked() {
			a.pl.TogglePlay()
		}
		if iconButton(c.Key("roam-now-next"), iconNext, 18, p.muted, T("Next")).Clicked() {
			a.pl.Next()
		}
	})
}

// roamPlatforms 是各平台自己的漫游入口：每个来源一组站点卡，点了播单源电台。
func (a *app) roamPlatforms(c *ui.Context) {
	libs := a.roamSources()
	if len(libs) == 0 {
		return
	}
	p := a.pal
	ui.Text(c, T("Roam One Source")).FontSize(19).FontWeight(700).LetterSpacing(-0.3).Margin(34, 0, 12, 0)
	for _, lib := range libs {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Margin(0, 6, 10, 0).Children(func() {
			ui.Text(c, lib.name()).FontSize(14).FontWeight(600)
			if lib.signedOut() {
				ui.Text(c, T("Sign in to use this source")).FontSize(12).TextColor(p.muted)
			} else if len(lib.stations) > 0 {
				ui.Text(c, Tf("%d stations", len(lib.stations))).FontSize(12).TextColor(p.faint)
			}
		})
		switch {
		case len(lib.stations) > 0:
			ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(20).Children(func() {
				for i := range lib.stations {
					a.stationCardFor(c, lib, &lib.stations[i])
				}
			})
			ui.Box(c).Height(18)
		case !lib.stationsOnce:
			ui.Text(c, T("Reading stations…")).FontSize(12.5).TextColor(p.muted).Padding(4, 8)
		default:
			ui.Text(c, T("This source has no stations")).FontSize(12.5).TextColor(p.muted).Padding(4, 8)
		}
	}
}

// roamConfigView 是来源配置弹层：每个平台一张卡，选站点、频率或关闭。
func (a *app) roamConfigView(c *ui.Context) {
	if !a.roam.config {
		return
	}
	p := a.pal
	ui.DialogBase(c.Key("roam-config"), &a.roam.config, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		w, _ := c.Size()
		// 深色下内容底与遮罩几乎同色，用侧栏底色把面板托起来。
		surface := p.bg
		if p.dark {
			surface = p.sidebar
		}
		panel.Width(min(560, max(1, w-40))).Padding(18).Gap(12).Radius(18).
			Background(surface).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		ui.Row(c.Key("roam-config-title")).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, T("Mixed Radio Sources")).FontSize(16).FontWeight(700)
				ui.Text(c, T("One station per source, saved as you choose")).FontSize(12).TextColor(p.muted)
			})
			iconButton(c.Key("roam-config-close"), iconX, 16, p.muted, T("Close")).OnClick(func() { a.roam.config = false })
		})
		ui.Text(c, T("Personal recommendations need a signed-in account; sources that can't answer are skipped and the rest keep playing.")).
			FontSize(11.5).TextColor(p.muted)
		if a.roamLive() {
			ui.Text(c, T("Changing sources won't interrupt the song playing; it applies to the next songs.")).
				FontSize(11.5).TextColor(p.muted)
		}
		// 内容少时不撑满：按来源数估一个高度，来源多时再在固定高度里滚动。
		listHeight := float32(min(460, max(180, 40+len(a.roamSources())*150)))
		ui.Scroll(c.Key("roam-config-list")).Height(listHeight).Children(func() {
			for _, lib := range a.roamSources() {
				a.roamSourceCard(c, lib)
			}
			if len(a.roamSources()) == 0 {
				ui.Text(c, T("No source can roam yet")).FontSize(13).TextColor(p.muted).Padding(8, 10)
			}
		})
	})
}

// roamSourceCard 是配置弹层里的一个来源：启用状态、账号提示、站点与频率选择。
func (a *app) roamSourceCard(c *ui.Context, lib *library) {
	p := a.pal
	selected := a.roam.picks[lib.id]
	ui.Column(c).Padding(14).Gap(8).Radius(14).Background(p.bg).Border(1, p.hairline).Margin(0, 0, 10, 0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, lib.name()).FontSize(14).FontWeight(700).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			status := T("Off")
			if selected != "" {
				status = T("Enabled")
				if name := a.roamStationName(lib); name != "" {
					status += " · " + name
				}
			}
			ui.Text(c, status).FontSize(12).TextColor(p.accent).SingleLine()
		})
		hint := T("Signed in")
		if lib.signedOut() {
			hint = T("Not signed in, recommendations need an account")
		}
		ui.Text(c, hint).FontSize(11.5).TextColor(p.muted)
		ui.Row(c).Wrap().Gap(8).Children(func() {
			if a.sourceChip(c, "roam-off-"+lib.id, T("Off"), selected == "") {
				delete(a.roam.picks, lib.id)
				a.roam.closed[lib.id] = true
				a.saveRoamConfig()
			}
			for _, st := range lib.stations {
				st := st
				if a.sourceChip(c, "roam-st-"+lib.id+"-"+st.ID, st.Name, selected == st.ID) {
					a.roam.picks[lib.id] = st.ID
					delete(a.roam.closed, lib.id)
					a.saveRoamConfig()
				}
			}
		})
		if selected != "" {
			for _, st := range lib.stations {
				if st.ID == selected && st.Description != "" {
					ui.Text(c, st.Description).FontSize(11.5).TextColor(p.muted).MaxLines(2)
				}
			}
			ui.Text(c, T("How often")).FontSize(11.5).TextColor(p.muted)
			ui.Row(c).Wrap().Gap(8).Children(func() {
				for _, weight := range []int{1, 2, 3} {
					if a.sourceChip(c, "roam-weight-"+lib.id+"-"+string(rune('0'+weight)), roamWeightLabel(weight), a.roam.weights[lib.id] == weight) {
						a.roam.weights[lib.id] = weight
						a.saveRoamConfig()
					}
				}
			})
		}
		if len(lib.stations) == 0 {
			msg := T("This source has no stations")
			if !lib.stationsOnce {
				msg = T("Reading stations…")
			}
			ui.Text(c, msg).FontSize(11.5).TextColor(p.muted)
		}
		if msg := a.roam.errs[lib.id]; msg != "" {
			ui.Text(c, msg).FontSize(11.5).TextColor(amber(p))
		}
	})
}
