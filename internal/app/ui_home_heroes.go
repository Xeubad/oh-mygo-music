package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/local"
	"mygo-music/internal/music"
)

func (a *app) homeHeroes(l homeLayout, feature *music.Section, picks []music.Link, lists []music.Playlist, recent []music.Track, tr *music.Track) {
	w, scale, large := l.width, l.scale, l.stations
	p, lib := a.pal, a.library
	// 本地源的最近播放与个人历史共用一个入口。
	if lib.id == local.ID && feature != nil && feature.MorePage == "" && len(recent) > 0 {
		feature = nil
	}
	ui.Row().Style(s.Height(36+22*scale), s.Align(s.Center), s.Gap(8), s.Padding(0, 0, 6, 0)).Children(func() {
		ui.Text(greeting(ui.Current().Now())).Style(s.FontSize(23+8*scale), s.FontWeight(700), s.SingleLine(true))
		name := lib.name()
		if lib.account != nil && lib.account.Name != "" {
			name = lib.account.Name
		}
		ui.Text(name).Style(s.FontSize(15), s.TextColor(p.muted), s.Grow(1), s.MinWidth(0), s.Shrink(1), s.SingleLine(true))
		if !large && len(lib.stations) > 0 {
			st := &lib.stations[0]
			pillButton(iconWaveform, st.Name, p.subtle, p.text).Style(s.Height(29), s.MaxWidth(150)).OnClick(func() { a.playStation(lib, st) })
		}
		if feature != nil {
			pillButton(iconWall, T("Browse as Wall"), p.subtle, p.text).Style(s.Height(29)).OnClick(func() { a.browseWall(feature.Title, feature.Tracks) })
		}
		if lib.signedOut() {
			pillButton(iconUser, T("Sign In"), p.text, p.bg).Style(s.Height(29)).OnClick(func() { a.promptSignIn(lib) })
		} else if lib.id == local.ID {
			pillButton(iconFolder, T("Add Local Music"), p.subtle, p.text).Label(T("Add a Music Folder")).Style(s.Height(29)).OnClick(a.addMusicFolder)
		}
	})
	h, gap := 108+66*scale, float32(12)
	if w >= wideHome {
		h, gap = h+38*scale, 20
	}
	ui.Row().Style(s.Gap(gap)).Children(func() {
		switch {
		case feature != nil:
			songs := feature.Tracks
			ours := ui.NewMemo(func() bool { a.ps.queueRev.Get(); a.ps.track.Get(); same, _ := a.dailyPlaying(songs); return same })
			playing := ui.NewMemo(func() bool { return ours.Get() && a.ps.playing.Get() })
			a.homePick(feature.Title, dailyArtists(songs), homeCovers(songs, tr), h, w, func() {
				if feature.MorePage != "" {
					a.open(route{page: pageBrowse, id: feature.MorePage})
				} else {
					a.open(route{page: pageSection, query: "0"})
				}
			}, func() {
				if !songs[firstPlayable(songs)].Unavailable {
					a.dailyPlayButton(feature.Title, songs, ours, playing)
				}
			})
		case len(picks) > 0:
			daily := picks[0]
			open := func() { a.open(route{page: pageBrowse, src: lib.id, id: daily.Page}) }
			a.homePick(daily.Title, daily.Subtitle, addHomeCover(nil, daily.ImageURL, nil), h, w, open, func() {
				pillButton(iconForward, T("Open"), p.text, p.bg).Style(s.Height(32)).OnClick(open)
			})
			if len(picks) > 1 {
				a.homeLinks(picks[1:], h)
			}
		case len(lists) > 0:
			var covers []homeCover
			for _, pl := range lists {
				covers = addHomeCover(covers, pl.ImageURL, nil)
			}
			first := lists[0]
			a.homePick(T("Start Listening"), first.Name, covers, h, w, func() {
				a.open(route{page: pagePlaylist, src: lib.id, id: first.ID})
			}, func() {
				pillButton(iconPlay, T("Play"), p.text, p.bg).Style(s.Height(32)).OnClick(func() { a.loadPlaylist(lib, first.ID, true) })
			})
		case lib.home != nil && len(lib.home.Sections) > 0:
			sec := lib.home.Sections[0]
			if len(sec.Albums) > 0 && sec.MorePage != "" {
				var covers []homeCover
				for _, al := range sec.Albums {
					covers = addHomeCover(covers, al.ImageURL, nil)
					if len(covers) == 3 {
						break
					}
				}
				open := func() { a.open(route{page: pageBrowse, src: lib.id, id: sec.MorePage}) }
				a.homePick(sec.Title, lib.name(), covers, h, w, open, func() { pillButton(iconForward, T("See All"), p.text, p.bg).Style(s.Height(32)).OnClick(open) })
			}
		}
		if tr != nil {
			a.homePlayback(tr, h, w)
		} else if len(recent) > 0 && (feature == nil || feature.Title != T("Recently Played")) {
			start := firstPlayable(recent)
			a.homePick(T("Recently Played"), recent[start].Name+" · "+i18n.Songs(len(recent)), homeCovers(recent, nil), h, w, func() { a.open(route{page: pageRecent}) }, func() {
				pillButton(iconPlay, T("Play"), p.text, p.bg).Label(T("Play") + " · " + T("Recently Played")).Disabled(recent[start].Unavailable).Style(s.Height(32)).OnClick(func() {
					a.playQueueFromRoute(route{page: pageRecent, src: lib.id}, T("Recently Played"), recent, start)
				})
			})
		}
	})
	if large {
		ui.Row().Style(s.Gap(12), s.Margin(12, 0, 0, 0)).Children(func() {
			for i := range min(3, len(lib.stations)) {
				st := &lib.stations[i]
				ui.ButtonBase().Key(st.ID).Label(st.Name).Style(s.Height(52), s.Grow(1), s.Basis(0), s.MaxWidth(w/3), s.MinWidth(0), s.Padding(0, 12), s.Align(s.Center), s.Gap(10), s.Background(p.subtle), s.Radius(10), s.Hover(s.Background(p.hover))).OnClick(func() { a.playStation(lib, st) }).Children(func() {
					if st.ImageURL != "" {
						a.cover(st.ImageURL, 96, 36, 6)
					} else {
						ui.Icon(iconWaveform).Style(s.Width(20), s.Height(20), s.TextColor(p.accent))
					}
					ui.Text(st.Name).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
					ui.Icon(iconPlay).Style(s.Width(14), s.Height(14))
				})
			}
		})
	}
	if feature != nil && len(lists)+len(recent) == 0 {
		ui.Box().Style(s.Height(cardRowGap - 16))
	}
}

type homeCover struct {
	url   string
	track *music.Track
}

func addHomeCover(covers []homeCover, url string, tr *music.Track) []homeCover {
	if len(covers) < 3 && url != "" && !slices.ContainsFunc(covers, func(c homeCover) bool { return c.url == url }) {
		return append(covers, homeCover{url, tr})
	}
	return covers
}

// 去重和避开当前封面会打乱下标，单曲菜单要跟着实际展示的歌走。
func homeCovers(songs []music.Track, current *music.Track) []homeCover {
	var covers []homeCover
	var fallback *music.Track
	for i := range songs {
		tr := &songs[i]
		if fallback == nil || fallback.Album.ImageURL == "" && tr.Album.ImageURL != "" {
			fallback = tr
		}
		if current != nil && tr.Album.ImageURL == current.Album.ImageURL {
			continue
		}
		covers = addHomeCover(covers, tr.Album.ImageURL, tr)
		if len(covers) == 3 {
			break
		}
	}
	if len(covers) == 0 && fallback != nil {
		return []homeCover{{fallback.Album.ImageURL, fallback}}
	}
	return covers
}

// 四个入口共用主卡的高度，缺封面也保留原位，避免单独掉到下一行。
func (a *app) homeLinks(links []music.Link, h float32) {
	p, lib := a.pal, a.library
	size := min(76, (h-12)/2-16)
	ui.Box().Style(s.Grow(1.32), s.Basis(0), s.MinWidth(0), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(12), s.Height(h)).Children(func() {
		for _, link := range links {
			b := ui.ButtonBase().Key(link.Page).Label(link.Title).Style(s.Align(s.Center), s.MinWidth(0), s.Gap(12), s.Radius(12), s.Padding(8, 12), s.Background(p.subtle), s.Hover(s.Background(p.hover)))
			b.OnClick(func() { a.open(route{page: pageBrowse, src: lib.id, id: link.Page}) }).Children(func() {
				a.cover(link.ImageURL, 160, size, 7).Style(s.NoShrink(true))
				ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(link.Title).Style(s.FontSize(16), s.FontWeight(600), s.SingleLine(true))
					if link.Subtitle != "" && size >= 48 {
						ui.Text(link.Subtitle).Style(s.FontSize(12), s.TextColor(p.muted), s.MaxLines(2))
					}
				})
				ui.Icon(iconForward).Style(s.Width(13), s.Height(13), s.TextColor(p.muted))
			})
		}
	})
}

func (a *app) homePick(title, sub string, covers []homeCover, h, w float32, open, play func()) {
	p := a.pal
	ui.ButtonBase().Label(title).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(h), s.Gap(8), s.Padding(0, 16), s.Background(p.subtle), s.Hover(s.Background(p.hover)), s.Radius(14), s.Align(s.Center)).OnClick(open).Children(func() {
		if len(covers) > 0 && w >= wideHome {
			a.homeTint(covers[0].url, 160)
		}
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Start), s.Gap((h-90)/7)).Children(func() {
			ui.Text(title).Style(s.FontSize(h/9+9), s.FontWeight(700), s.SingleLine(true))
			ui.Text(sub).Style(s.FontSize(13), s.TextColor(p.muted), s.SingleLine(true))
			play()
		})
		size := min(h*.65, w*.122)
		if w >= wideHome && len(covers) == 1 {
			size = h * .76
		}
		n := len(covers)
		if n == 0 {
			return
		}
		ui.Box().Style(s.Width(size*(1+.32*float32(n-1))), s.Height(size), s.NoShrink(true)).Children(func() {
			for i := n - 1; i >= 0; i-- {
				art := a.cover(covers[i].url, 160, size, 7).Style(s.Position(s.Absolute), s.Right(size*.32*float32(i)), s.Top(0), s.Rotate(-5*float32(i)), s.Shadow(s.BoxShadow{Y: 4, Blur: 10, Color: p.cardShade}))
				if tr := covers[i].track; tr != nil {
					art.Label(Tf("%s cover", tr.Name)).ContextMenu(a.songItems(tr, ""))
				}
			}
		})
	})
}
