package app

import (
	"strings"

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
	compact := ui.Current().Size().Get().Height < 680
	if lib.home != nil && len(lib.home.Sections) > 0 {
		a.browseRows(lib.home, "", func() {
			a.homeOverview(compact)
			ui.Text(lib.name()).Style(s.FontSize(18), s.FontWeight(600), s.Margin(0, 0, 10, 0))
		})
		return
	}
	top, bottom := a.insets()
	ui.ScrollView().Key(a.route).TrackScroll(a.pageScroll).Style(s.Grow(1), s.Padding(top+pageGap, pagePad, bottom+32, pagePad)).ScrollbarInsets(s.Pad(top, 0, bottom, 0)).Children(func() {
		a.homeOverview(compact)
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

func (a *app) homeOverview(compact bool) {
	ui.DynamicOn(a.ps.track.Get, func(tr *music.Track) {
		if tr != nil {
			a.continueListening(tr, compact)
		} else {
			a.welcome(compact)
		}
	})
	lists := a.homePlaylists()
	if len(lists) > 0 {
		a.homeHeading(T("Your Playlists"), pagePlaylists, compact)
		a.playlistShelf(lists[:min(6, len(lists))], 6)
	}
	recent := a.listeningHistory()
	if len(recent) > 0 {
		a.homeHeading(T("Recently Played"), pageRecent, compact)
		recent = recent[:min(8, len(recent))]
		ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.GapX(28), s.Height(float32((len(recent)+1)/2)*52)).Children(func() {
			for i := range recent {
				tr := &recent[i]
				row := ui.ButtonBase().Key(trackKey{tr.Source, tr.ID}).Label(tr.Name).Style(s.Height(52), s.Radius(7), s.Padding(0, 4), s.Gap(10), s.Align(s.Center), s.Hover(s.Background(a.pal.hover)))
				row.OnClick(func() { a.playTrackFrom(T("Recently Played"), recent, i) }).Children(func() {
					a.cover(tr.Album.ImageURL, 96, 38, 5)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
						ui.Text(tr.Name).Style(s.FontSize(14), s.FontWeight(500), s.SingleLine(true))
						ui.Text(tr.ArtistNames()).Style(s.FontSize(12), s.TextColor(a.pal.faint), s.SingleLine(true))
					})
					if tr.Duration > 0 {
						ui.Text(clock(tr.Length())).Style(s.FontSize(12), s.TextColor(a.pal.faint), s.FontFeatures("tnum"))
					}
					a.songMoreButton(tr, "", 15, a.pal.muted, Tf("More: %s", tr.Name))
				})
			}
		})
	}
	ui.Box().Style(s.Height(16))
}

func (a *app) homeHeading(title string, page pageKind, compact bool) {
	h := float32(64)
	if compact {
		h = 49
	}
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

func (a *app) playlistShelf(lists []homePlaylist, cols int) {
	// 同一组歌单只在来源混合时单列平台名，留足第二行，避免压到下一组。
	mixed := false
	for _, item := range lists {
		if item.lib != lists[0].lib {
			mixed = true
			break
		}
	}
	size := ui.Current().Size()
	rows := (len(lists) + cols - 1) / cols
	height := func() float32 {
		w := (size.Get().Width - sidebarWidth - 2*pagePad - float32(cols-1)*16) / float32(cols)
		extra := float32(52)
		if mixed {
			extra = 68
		}
		return max(0, float32(rows)*(w+extra)-22)
	}
	ui.Box().Style(s.Columns(s.Repeat(cols, s.Fr(1))), s.GapX(16), s.GapY(22), s.Height(height)).Children(func() {
		for _, item := range lists {
			pl, lib := item.pl, item.lib
			r := route{page: pagePlaylist, src: lib.id, id: pl.ID}
			play := func() { a.loadPlaylist(lib, pl.ID, true) }
			var b ui.Element
			if mixed {
				b = a.coverCard(pl.Name, pl.ImageURL, lib.name(), play)
			} else {
				b = a.coverTile(pl.ImageURL, iconNote, play).Label(pl.Name)
				b.Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
						ui.Text(pl.Name).Style(s.FontSize(13.5), s.FontWeight(500), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
						if pl.TrackCount > 0 && (wideTrackLayout() || len([]rune(pl.Name)) <= 4) {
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
		a.playlistShelf(a.homePlaylists(), a.columns(132))
	})
}

func (a *app) continueListening(tr *music.Track, compact bool) {
	size, inset, gap, font := float32(188), float32(36), float32(12), float32(50)
	if compact {
		size, inset, gap, font = 134, 22, 6, 32
	}
	label := T("Continue Listening")
	background := tr.Album.ImageURL
	if src := a.playSource; src != nil && src.title != "" {
		label += "  ·  " + src.title
		if lib := a.libOf(src.r.src); lib != nil && src.r.page == pagePlaylist {
			if pl := lib.playlists[src.r.id]; pl != nil && pl.ImageURL != "" {
				background = pl.ImageURL
			}
		}
	} else if lib := a.libOf(tr.Source); lib != nil {
		label += "  ·  " + lib.name()
	}
	art := ui.NewMemo(func() *artwork { return a.art.watch(sized(background, 600), false) })
	card := ui.Row().Key("resume").Style(s.Height(size+inset), s.Padding(0, inset), s.Gap(18), s.Align(s.Center), s.Radius(12), s.Overflow(s.Clip), s.Background(s.Hex("#263344")))
	card.Children(func() {
		// 歌单配图已由封面缓存管理，播放进度不触发重新取色。
		ui.DynamicOn(art.Get, func(img *artwork) {
			deep, rich := dailyColors(img)
			if bmp := bitmap(img); bmp != nil {
				ui.Image(bmp).Fit(ui.Cover).Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0), s.Radius(12))
			}
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0), s.Radius(12), ui.GradientFill(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: deep.Alpha(0.99), At: 0}, {Color: deep.Alpha(0.85), At: 0.35}, {Color: rich.Alpha(0.38), At: 0.82}, {Color: deep.Alpha(0.45), At: 1},
			}}))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(gap), s.Align(s.Start)).Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.TextColor(white.Alpha(0.78)), s.SingleLine(true))
			ui.Text(tr.Name).Style(s.Font(titleFont), s.FontSize(font), s.LineHeight(1.12), s.FontWeight(600), s.TextColor(white), s.SingleLine(true)).Tooltip(tr.Name)
			meta := strings.Trim(strings.Join([]string{tr.ArtistNames(), tr.Album.Name}, "  ·  "), " ·")
			if meta != "" {
				ui.Text(meta).Style(s.FontSize(13), s.TextColor(white.Alpha(0.92)), s.SingleLine(true))
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.DynamicOn(a.ps.playing.Get, func(playing bool) {
					icon, text := iconPlay, T("Resume")
					if playing {
						icon, text = iconPause, T("Pause")
					}
					b := pillButton(icon, text, white, s.Hex("#14171c")).Label(text).Style(s.Radius(20)).OnClick(a.pl.TogglePlay)
					b.Children(func() {
						ui.Text(func() string { return clock(a.ps.pos.Get()) }).Style(s.FontSize(12), s.FontFeatures("tnum"))
					})
				})
				iconButton(iconLyrics, 18, white, T("Lyrics")).Style(s.Background(white.Alpha(0.12))).OnClick(func() {
					a.choosePane(paneLyrics)
					a.nowPlaying.Set(true)
				})
			})
		})
		ui.ButtonBase().Label(T("Open Now Playing")+" · "+tr.Name).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(9), s.Shadow(s.BoxShadow{Y: 7, Blur: 18, Color: s.RGBA(0, 0, 0, 0.23)})).OnClick(func() {
			a.nowPlaying.Set(true)
		}).Children(func() { a.cover(tr.Album.ImageURL, 600, size, 9) })
	})
}

func (a *app) welcome(compact bool) {
	p, lib := a.pal, a.library
	height := float32(210)
	if compact {
		height = 164
	}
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
