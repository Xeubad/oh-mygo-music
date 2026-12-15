package app

import (
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/local"
	"mygo-music/internal/music"
)

// 内容区足够宽时，日推、推荐入口和播放控制可以并排，窄窗保留双主卡。
const wideHome = 1440

func (a *app) homePage() {
	lib := a.library
	top, bottom := a.insets()
	w := a.pageWidth()
	h := ui.Current().Size().Get().Height - top - bottom - pageGap
	recent := a.listeningHistory()
	layout := measureHome(w, h, len(lib.stations) > 0, len(recent) > 0 && len(a.mine)+len(a.saved) > 0)
	limit := layout.cols
	if layout.split {
		limit *= 2
	}
	lists := a.homeLists(limit)
	var feature *music.Section
	var picks []music.Link
	if lib.home != nil && len(lib.home.Sections) > 0 {
		page := *lib.home
		page.Sections = slices.Clone(page.Sections)
		// 保留源分区下标供详情和翻页使用，主卡只从展示副本移走。
		first := &page.Sections[0]
		if len(first.Tracks) > 0 {
			feature = &lib.home.Sections[0]
			first.Tracks, first.Title, first.MorePage = nil, "", ""
			if len(page.Sections) == 1 && len(browseLayout(&page, "", 1, 1)) == 0 {
				page.Sections = append(page.Sections, music.Section{Tracks: feature.Tracks})
			}
		}
		seen := make(map[string]bool)
		for _, pl := range lists {
			seen[pl.ID] = true
		}
		for i := range page.Sections {
			sec := &page.Sections[i]
			// 日推可能只提供跳转入口。宽窗连同本组快捷入口一起前移，原分区留给返回和缩放。
			if feature == nil && picks == nil && len(sec.Links) > 0 && sec.Links[0].Page == "daily" &&
				!sec.Circles && !sec.Pager && (!sec.OneRow || sec.Columns >= len(sec.Links)) {
				n := 1
				if w >= wideHome && len(sec.Links) <= 5 {
					n = len(sec.Links)
				}
				picks, sec.Links = sec.Links[:n], sec.Links[n:]
			} else if len(sec.Playlists) == 0 {
				continue
			}
			sec.Playlists = slices.DeleteFunc(slices.Clone(sec.Playlists), func(pl music.Playlist) bool {
				duplicate := seen[pl.ID]
				seen[pl.ID] = true
				return duplicate
			})
			if len(sec.Links)+len(sec.Playlists) == 0 && sec.Title != "" && sec.MorePage == "" &&
				len(browseLayout(&music.Browse{Sections: []music.Section{*sec}}, "", 1, 1)) == 1 {
				sec.Title = ""
			}
		}
		a.browseRows(&page, "", func() { a.homeOverview(layout, feature, picks, lists, recent) })
		return
	}
	ui.ScrollView().Key(a.route).TrackScroll(a.pageScroll).Style(s.Grow(1), s.Padding(top+pageGap, pagePad, bottom+32, pagePad)).ScrollbarInsets(s.Pad(top, 0, bottom, 0)).Children(func() {
		a.homeOverview(layout, nil, nil, lists, recent)
		if lib.homeErr != "" {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text(lib.homeErr).Style(s.FontSize(13), s.TextColor(a.pal.muted), s.Shrink(1))
				a.remedy()
				ui.Button(T("Retry")).OnClick(func() { a.loadHome(lib); bump(a.pageRev) })
			})
		} else if lib.homeLoading && len(lib.recent) == 0 && len(lib.mine) == 0 && len(lib.saved) == 0 {
			a.homeSkeleton(a.pageShimmer(), lib.can("home"))
		}
	})
}

type homeLayout struct {
	width, scale, shelfWidth, gap float32
	cols                          int
	split, stations               bool
}

// 先扣掉独立电台行，再让主卡、两排歌单和六行历史一起长高。分区去重和渲染共用列数。
func measureHome(w, h float32, stations, both bool) homeLayout {
	l := homeLayout{width: w, shelfWidth: w, cols: max(6, int((w+20)/176)), split: both && w >= 580}
	l.stations = stations && h >= 690
	if l.stations {
		h -= 64
	}
	l.scale = max(0, min(1, (h-420)/200))
	if !l.split {
		return l
	}
	l.gap = min(44, w*.045)
	if w < 1100 {
		l.shelfWidth, l.cols = min(w*.455, 267+134*l.scale), 3
		return l
	}
	l.scale = max(0, min(1, (h-420)/335))
	l.shelfWidth = (w - l.gap) / 2
	// 每张封面从 84 到 178 像素，另留 16 像素列距。仅拉宽窗口时增加列数。
	l.cols = max(4, int(math.Ceil(float64((l.shelfWidth+16)/(100+94*l.scale)))))
	return l
}

func (a *app) homeLists(limit int) []music.Playlist {
	lists := make([]music.Playlist, 0, limit)
	for _, group := range [][]music.Playlist{a.mine, a.saved} {
		for _, pl := range group {
			if !slices.ContainsFunc(lists, func(other music.Playlist) bool { return other.ID == pl.ID }) {
				lists = append(lists, pl)
				if len(lists) == limit {
					return lists
				}
			}
		}
	}
	return lists
}

func (a *app) homeOverview(l homeLayout, feature *music.Section, picks []music.Link, lists []music.Playlist, recent []music.Track) {
	ui.DynamicOn(a.ps.track.Get, func(tr *music.Track) {
		if tr != nil && tr.Source != "" && tr.Source != a.id {
			tr = nil
		}
		if tr == nil && a.home == nil && len(lists)+len(recent) == 0 {
			a.welcome(l.scale)
			return
		}
		a.homeHeroes(l, feature, picks, lists, recent, tr)
	})
	historyWidth := l.width
	if l.split {
		historyWidth -= l.shelfWidth + l.gap
	}
	ui.Row().Style(s.Gap(l.gap), s.Align(s.Start)).Children(func() {
		if len(lists) > 0 {
			ui.Column().Style(s.Width(l.shelfWidth), s.NoShrink(true)).Children(func() {
				a.homeHeading(T("Your Playlists"), pagePlaylists, l.scale)
				a.playlistShelf(lists, l.cols, l.shelfWidth)
			})
		}
		if l.split || len(lists) == 0 && len(recent) > 0 {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				a.homeRecent(recent, l.scale, historyWidth, l.split)
			})
		}
	})
	if !l.split && len(lists) > 0 && len(recent) > 0 {
		a.homeRecent(recent, l.scale, l.width, false)
	}
	ui.Box().Style(s.Height(16))
}

func (a *app) homeRecent(recent []music.Track, scale, width float32, split bool) {
	a.homeHeading(T("Recently Played"), pageRecent, scale)
	cols, rows := max(2, int(width/420)), 4
	if split {
		rows = 6
		if width < 690 {
			cols = 1
		}
	}
	h, cover, font := 39+15*scale, 32+10*scale, float32(13.5)
	if width >= 690 {
		h, cover, font = h+12*scale, cover+8*scale, 15
	}
	cell := (width - 24*float32(cols-1)) / float32(cols)
	// 只截短首页的展示，点歌后仍能顺着完整的最近播放列表听。
	n := min(cols*rows, len(recent))
	ui.Box().Style(s.Columns(s.Repeat(cols, s.Fr(1))), s.GapX(24), s.Height(float32((n+cols-1)/cols)*h)).Children(func() {
		for i := range n {
			tr := &recent[i]
			row := ui.ButtonBase().Key(trackKey{tr.Source, tr.ID}).Label(tr.Name).Disabled(tr.Unavailable).Style(s.Height(h), s.Radius(6), s.Gap(9), s.Align(s.Center), s.Hover(s.Background(a.pal.hover)))
			row.OnClick(func() {
				a.playSource = &playSource{title: T("Recently Played"), r: route{page: pageRecent, src: a.id}, row: i}
				a.pl.PlayTrack(recent, i)
			}).Children(func() {
				a.cover(tr.Album.ImageURL, 96, cover, 5).Style(s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(1)).Children(func() {
					playbackTitleRow(tr.Name, font, 1, a.pal.text, a.pal)
					ui.Text(tr.ArtistNames()).Style(s.FontSize(font-2), s.TextColor(a.pal.muted), s.SingleLine(true))
				})
				if cell >= 480 && tr.Album.Name != "" {
					ui.Text(tr.Album.Name).Style(s.Width(cell*.3), s.FontSize(13), s.TextColor(a.pal.muted), s.SingleLine(true))
				}
				if tr.Duration > 0 {
					ui.Text(clock(tr.Length())).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.FontFeatures("tnum"))
				}
				a.songMoreButton(tr, "", 15, a.pal.muted, Tf("More: %s", tr.Name))
			})
		}
	})
}

func (a *app) homeHeading(title string, page pageKind, scale float32) {
	h := 36 + 17*scale
	ui.Row().Style(s.Height(h), s.Align(s.Center)).Children(func() {
		ui.Text(title).Style(s.Grow(1), s.FontSize(18), s.FontWeight(600))
		ui.ButtonBase().Label(title+" · "+T("See All")).Style(s.Height(30), s.Gap(4), s.Align(s.Center), s.TextColor(a.pal.faint), s.Hover(s.TextColor(a.pal.text))).OnClick(func() {
			a.open(route{page: page})
		}).Children(func() {
			ui.Text(T("All")).Style(s.FontSize(12))
			ui.Icon(iconForward).Style(s.Width(12), s.Height(12))
		})
	})
}

func (a *app) playlistShelf(lists []music.Playlist, cols int, width float32) {
	lib := a.library
	gap := float32(16)
	if width < 360 {
		gap = 10
	}
	rows := (len(lists) + cols - 1) / cols
	w := max(0, (width-float32(cols-1)*gap)/float32(cols))
	height := max(0, float32(rows)*(w+26+gap)-gap)
	ui.Box().Style(s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(gap), s.Height(height)).Children(func() {
		for i := range lists {
			pl := &lists[i]
			r := route{page: pagePlaylist, src: lib.id, id: pl.ID}
			play := func() { a.loadPlaylist(lib, pl.ID, true) }
			b := a.coverTile(pl.ImageURL, iconNote, play).Style(s.Gap(6)).Label(pl.Name)
			b.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					ui.Text(pl.Name).Style(s.FontSize(13.5), s.FontWeight(500), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
					if pl.TrackCount > 0 && w >= 115 {
						ui.Text(i18n.Songs(pl.TrackCount)).Style(s.FontSize(11), s.TextColor(a.pal.faint), s.SingleLine(true), s.NoShrink(true))
					}
				})
			})
			b.Key(r).OnClick(func() { a.open(r) }).Tooltip(lib.name() + " · " + pl.Name)
		}
	})
}

func (a *app) allPlaylistsPage() {
	top, bottom := a.insets()
	ui.ScrollView().Key(a.route).TrackScroll(a.pageScroll).Style(s.Grow(1), a.pagePadding(top+pageGap, pagePad, bottom+32)).Children(func() {
		a.heading(T("Your Playlists"), "")
		lists := slices.Concat(a.mine, a.saved)
		a.playlistShelf(lists, a.cardColumns(len(lists), 156), a.pageWidth())
	})
}

func (a *app) homeNext() {
	ui.DynamicOn(a.nextTrackName, func(name string) {
		if name == "" {
			return
		}
		label := T("Next") + "  " + name
		ui.ButtonBase().Key("home-next").Label(label).Tooltip(label).Style(s.Height(24), s.Align(s.Center), s.Gap(6), s.Radius(4), s.MinWidth(0), s.Shrink(1), s.TextColor(a.pal.muted), s.Hover(s.Background(a.pal.hover))).OnClick(func() {
			a.queueDrawer.current = 0
			a.queueOpen.Set(true)
		}).Children(func() {
			ui.Icon(iconQueue).Style(s.Width(14), s.Height(14))
			ui.Text(label).Style(s.FontSize(12.5), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			ui.Icon(iconForward).Style(s.Width(12), s.Height(12))
		})
	})
}

func (a *app) welcome(scale float32) {
	p, lib := a.pal, a.library
	height := min(210, 142+90*scale)
	title, sub := T("Start listening"), lib.name()
	if lib.can("search") {
		sub = Tf("Search in %s", lib.name())
	}
	switch {
	case lib.id == local.ID && a.local != nil && a.local.Scanning():
		title, sub = T("Looking for music…"), T("Songs will show here as they're found.")
	case lib.id == local.ID && a.local != nil && len(a.local.Folders()) > 0 && lib.home == nil && len(lib.mine) == 0 && !lib.homeLoading:
		title, sub = T("No music found"), T("There are no music files in the folders you chose. Try another.")
	case lib.account != nil:
		title = greeting(ui.Current().Now())
	case lib.signedOut():
		sub = Tf("Sign in to %s", lib.name())
	case a.local == nil:
		title = T("Nothing here yet")
	}
	ui.Column().Key("welcome").Style(s.Height(height), s.Background(p.subtle), s.Radius(12), s.Padding(0, 28), s.Align(s.Start), s.Justify(s.Center), s.Gap(10)).Children(func() {
		ui.Text(title).Style(s.Font(titleFont), s.FontSize(30), s.FontWeight(600), s.SingleLine(true))
		ui.Text(sub).Style(s.FontSize(13), s.TextColor(p.muted), s.SingleLine(true))
		ui.Row().Style(s.Gap(12), s.Margin(6, 0, 0, 0)).Children(func() {
			if lib.id == local.ID && a.local != nil {
				pillButton(iconFolder, T("Add Local Music"), p.text, p.bg).Label(T("Add a Music Folder")).OnClick(a.addMusicFolder)
			}
			if lib.signedOut() {
				pillButton(iconUser, T("Sign In"), p.text, p.bg).OnClick(func() { a.promptSignIn(lib) })
			}
			if lib.id == local.ID {
				pillButton(iconGlobe, T("Connect an Online Source"), p.press.Over(p.bg), p.text).OnClick(func() { a.open(route{page: pagePlugins, id: communityTab}) })
			} else if lib.can("search") {
				pillButton(iconSearch, T("Search Songs"), p.press.Over(p.bg), p.text).OnClick(func() { a.searchBox.Focus() })
			}
		})
	})
}

func (a *app) recentPage() {
	recent := a.listeningHistory()
	a.trackRows(recent, true, func() {
		a.heading(T("Recently Played"), i18n.Songs(len(recent)))
		if len(recent) == 0 {
			a.empty(T("Play a song to see it here."))
		} else {
			a.trackListSelection(recent)
		}
	})
}
