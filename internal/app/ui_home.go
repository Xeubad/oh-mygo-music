package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/local"
	"mygo-music/internal/music"
)

// 首页只用已启动音源的缓存，不为填满卡片启动其他插件或触发登录。
type homePlaylist struct {
	lib *library
	pl  *music.Playlist
}

func (a *app) homePlaylists() []homePlaylist {
	var lists []homePlaylist
	for _, lib := range a.libs {
		for _, group := range [][]music.Playlist{lib.mine, lib.saved} {
			for i := range group {
				lists = append(lists, homePlaylist{lib, &group[i]})
			}
		}
	}
	return lists
}

func (a *app) homePage() {
	lib := a.library
	top, bottom := a.insets()
	w := a.pageWidth()
	// 扣掉顶栏和底栏，在可用高度 430 到 630 之间调整两列，避免窗口放大后反而少显示两首。
	h := ui.Current().Size().Get().Height - top - bottom - pageGap
	scale := max(0, min(1, (h-430)/200))
	if lib.home != nil && len(lib.home.Sections) > 0 {
		a.browseRows(lib.home, "", func() {
			a.homeOverview(w, scale)
			ui.Text(lib.name()).Style(s.FontSize(18), s.FontWeight(600), s.Margin(0, 0, 10, 0))
		})
		return
	}
	ui.ScrollView().Key(a.route).TrackScroll(a.pageScroll).Style(s.Grow(1), s.Padding(top+pageGap, pagePad, bottom+32, pagePad)).ScrollbarInsets(s.Pad(top, 0, bottom, 0)).Children(func() {
		a.homeOverview(w, scale)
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

func (a *app) homeOverview(w, scale float32) {
	ui.DynamicOn(a.ps.track.Get, func(tr *music.Track) {
		if tr != nil {
			a.continueListening(tr, scale)
		} else {
			a.welcome(scale)
		}
	})
	lists, recent := a.homePlaylists(), a.listeningHistory()
	lists = lists[:min(6, len(lists))]
	split := len(lists) > 0 && len(recent) > 0 && w >= 600
	gap := min(44, w*0.045)
	ui.Row().Style(s.Gap(gap), s.Align(s.Start)).Children(func() {
		if len(lists) > 0 {
			width, cols := w, 6
			if split {
				// 混合音源的卡片多一行来源，两排仍要与右侧六首歌等高。
				limit := 294 + 140*scale
				if mixedHomePlaylists(lists) {
					limit -= 3 * homeSourceHeight
				}
				width, cols = min(w*0.455, limit), 3
			}
			ui.Column().Style(s.Width(width), s.NoShrink(true)).Children(func() {
				a.homeHeading(T("Your Playlists"), pagePlaylists, scale)
				a.playlistShelf(lists, cols, width)
			})
		}
		if split || len(lists) == 0 && len(recent) > 0 {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				a.homeRecent(recent, scale, split)
			})
		}
	})
	if !split && len(lists) > 0 && len(recent) > 0 {
		a.homeRecent(recent, scale, false)
	}
	ui.Box().Style(s.Height(16))
}

func (a *app) homeRecent(recent []music.Track, scale float32, split bool) {
	a.homeHeading(T("Recently Played"), pageRecent, scale)
	cols, limit := 2, 8
	if split {
		cols, limit = 1, 6
	}
	h, cover := 41+15*scale, 32+10*scale
	// 只截短首页的展示，点歌后仍能顺着完整的最近播放列表听。
	n := min(limit, len(recent))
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
					playbackTitleRow(tr.Name, 13.5, 1, a.pal.text, a.pal)
					ui.Text(tr.ArtistNames()).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.SingleLine(true))
				})
				if tr.Duration > 0 {
					ui.Text(clock(tr.Length())).Style(s.FontSize(12), s.TextColor(a.pal.muted), s.FontFeatures("tnum"))
				}
				a.songMoreButton(tr, "", 15, a.pal.muted, Tf("More: %s", tr.Name))
			})
		}
	})
}

func (a *app) homeHeading(title string, page pageKind, scale float32) {
	h := 39 + 17*scale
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

const homeSourceHeight = 16

// homePlaylists 按音源连续追加，首尾相同即整组同源。
func mixedHomePlaylists(lists []homePlaylist) bool {
	return len(lists) > 1 && lists[0].lib != lists[len(lists)-1].lib
}

func (a *app) playlistShelf(lists []homePlaylist, cols int, width float32) {
	mixed := mixedHomePlaylists(lists)
	gap := float32(16)
	if width < 360 {
		gap = 10
	}
	rows := (len(lists) + cols - 1) / cols
	w := max(0, (width-float32(cols-1)*gap)/float32(cols))
	extra := float32(26)
	if mixed {
		extra += homeSourceHeight
	}
	height := max(0, float32(rows)*(w+extra+gap)-gap)
	ui.Box().Style(s.Columns(s.Repeat(cols, s.Fr(1))), s.Gap(gap), s.Height(height)).Children(func() {
		for _, item := range lists {
			pl, lib := item.pl, item.lib
			r := route{page: pagePlaylist, src: lib.id, id: pl.ID}
			play := func() { a.loadPlaylist(lib, pl.ID, true) }
			var b ui.Element
			if mixed {
				b = a.coverCard(pl.Name, pl.ImageURL, lib.name(), play).Style(s.Gap(6))
			} else {
				b = a.coverTile(pl.ImageURL, iconNote, play).Style(s.Gap(6)).Label(pl.Name)
				b.Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Text(pl.Name).Style(s.FontSize(13.5), s.FontWeight(500), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
						if pl.TrackCount > 0 && w >= 115 {
							ui.Text(i18n.Songs(pl.TrackCount)).Style(s.FontSize(11), s.TextColor(a.pal.faint), s.SingleLine(true), s.NoShrink(true))
						}
					})
				})
			}
			b.Key(r).OnClick(func() { a.open(r) }).Tooltip(lib.name() + " · " + pl.Name)
		}
	})
}

func (a *app) allPlaylistsPage() {
	top, bottom := a.insets()
	ui.ScrollView().Key(a.route).TrackScroll(a.pageScroll).Style(s.Grow(1), s.Padding(top+pageGap, pagePad, bottom+32, pagePad)).Children(func() {
		a.heading(T("Your Playlists"), "")
		a.playlistShelf(a.homePlaylists(), a.columns(132), a.pageWidth())
	})
}

func (a *app) continueListening(tr *music.Track, scale float32) {
	p := a.pal
	size, h := 132+76*scale, 142+90*scale
	gap, font := 4+6*scale, 32+18*scale
	compact := h < 194
	out := size * 0.36
	ui.Row().Key("resume").Style(s.Height(h), s.Align(s.Center), s.Gap(16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(p.hairline)).Children(func() {
		// 复用专辑封面的取色，只在唱片周围染色，进度变化不重新请求图片。
		ui.DynamicOn(func() *artwork { return a.art.watch(sized(tr.Album.ImageURL, 600), false) }, func(art *artwork) {
			if art == nil || art.failed {
				return
			}
			tint := art.tint
			ui.Box().Style(s.Position(s.Absolute), s.Top(-pageGap), s.Bottom(0), s.Right(0), s.Left(0)).PassThrough(true).Draw(func(q *ui.Painter, r ui.Rect) {
				q.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: 1 - (size*0.8)/max(1, r.W), Y: 0.5}, Radius: size * 0.78, Stops: []ui.GradientStop{
					{Color: tint.Alpha(0.4), At: 0.45}, {Color: tint.Alpha(0), At: 1},
				}}, 0)
			})
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(gap)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Height(24)).Children(func() {
				ui.Icon(iconWaveform).Style(s.Width(15), s.Height(15), s.TextColor(func() s.Color {
					if a.ps.playing.Get() {
						return p.accent
					}
					return p.muted
				}))
				ui.Text(func() string {
					if a.ps.playing.Get() {
						return T("Now Playing")
					}
					return T("Continue Listening")
				}).Style(s.FontSize(12.5), s.TextColor(p.muted), s.NoShrink(true))
				ui.DynamicOn(func() *playSource { a.ps.queueRev.Get(); return a.playSource }, func(src *playSource) {
					if src != nil && src.title != "" {
						a.sourceLink(p.muted, false)
					} else if lib := a.libOf(tr.Source); lib != nil {
						ui.Text(lib.name()).Style(s.FontSize(12), s.TextColor(p.muted), s.SingleLine(true), s.Shrink(1))
					}
				})
				if compact {
					a.homeNext()
				}
			})
			name, version := playbackTitle(tr.Name)
			if len([]rune(name)) > 10 {
				font *= 0.78
			}
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Tooltip(tr.Name).Children(func() {
				ui.Text(name).Style(s.Font(titleFont), s.FontSize(font), s.LineHeight(1.12), s.FontWeight(600), s.SingleLine(true), s.MinWidth(0), s.Shrink(1))
				if version != "" {
					ui.Text(version).Style(s.FontSize(12), s.Padding(2, 5), s.Background(p.hover), s.Radius(4), s.SingleLine(true), s.MaxWidth(84))
				}
			})
			a.artistLinks(tr, p.muted, p.text, true).Style(s.FontSize(14), s.SingleLine(true))
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.DynamicOn(a.ps.playing.Get, func(playing bool) {
					icon, text := iconPlay, T("Resume")
					if playing {
						icon, text = iconPause, T("Pause")
					}
					b := pillButton(icon, text, p.text, p.bg).Label(text).Style(s.Padding(0, 12), s.Height(34)).OnClick(a.pl.TogglePlay)
					b.Children(func() {
						ui.Text(func() string { return clock(a.ps.pos.Get()) }).Style(s.FontSize(12), s.FontFeatures("tnum"))
					})
				})
				open := func(icon *ui.SVG, text string, pane int) {
					pillButton(icon, text, s.Transparent, p.muted).Label(text).Style(s.Padding(0, 8), s.Height(32)).OnClick(func() {
						a.choosePane(pane)
						a.nowPlaying.Set(true)
					})
				}
				if tr.ShowID == "" || a.trackLib(tr).can("lyrics") {
					open(iconMic, T("Lyrics"), paneLyrics)
				}
				if tr.ShowID == "" {
					open(iconWaveform, T("Stage"), paneStage)
				}
			})
			if !compact {
				ui.Row().Style(s.Height(24)).Children(a.homeNext)
			}
		})
		ui.ButtonBase().Label(T("Open Now Playing")+" · "+tr.Name).Style(s.Width(size+out), s.Height(size), s.Margin(0, size*0.22, 0, 0), s.NoShrink(true), s.Justify(s.Start)).OnClick(func() {
			a.nowPlaying.Set(true)
		}).Children(func() {
			sleeveRecord(size, out)
			a.cover(tr.Album.ImageURL, 600, size, 8).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Shadow(s.BoxShadow{Y: 5, Blur: 14, Color: p.cardShade}))
		})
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
	title, sub := T("Start listening"), T("Search across your music and connected sources.")
	switch {
	case lib.id == local.ID && a.local != nil && a.local.Scanning():
		title, sub = T("Looking for music…"), T("Songs will show here as they're found.")
	case lib.id == local.ID && a.local != nil && len(a.local.Folders()) > 0 && lib.home == nil && len(lib.mine) == 0 && !lib.homeLoading:
		title, sub = T("No music found"), T("There are no music files in the folders you chose. Try another.")
	case lib.home != nil || len(lib.mine)+len(lib.saved)+len(lib.recent) > 0:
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
			if a.local != nil && a.libOf(local.ID) != nil {
				pillButton(iconFolder, T("Add Local Music"), p.text, p.bg).Label(T("Add a Music Folder")).OnClick(a.addMusicFolder)
			}
			if lib.signedOut() {
				pillButton(iconUser, T("Sign In"), p.text, p.bg).OnClick(func() { a.promptSignIn(lib) })
			}
			pillButton(iconGlobe, T("Connect an Online Source"), p.press.Over(p.bg), p.text).OnClick(func() { a.open(route{page: pagePlugins, id: communityTab}) })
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
