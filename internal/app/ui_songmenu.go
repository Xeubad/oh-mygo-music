package app

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

func (a *app) copyTrackList(tracks []music.Track) {
	lines := make([]string, 0, len(tracks))
	for _, tr := range tracks {
		line := tr.Name
		if artists := tr.ArtistNames(); artists != "" {
			line += " - " + artists
		}
		lines = append(lines, line)
	}
	if err := copyText(strings.Join(lines, "\n")); err != nil {
		a.toast = T("Could not copy track list")
		return
	}
	a.toast = Tf("Copied %d tracks", len(lines))
}

type songMoreState struct {
	open  bool
	track music.Track
	pid   string
}

func (a *app) songMenu(c *ui.Context, tr *music.Track, size float32, color ui.Color) ui.Element {
	return a.songMoreButton(c, tr, "", size, color, T("More"))
}

func (a *app) songMoreButton(c *ui.Context, tr *music.Track, pid string, size float32, color ui.Color, label string) ui.Element {
	return iconButton(c, iconMore, size, color, label).OnClick(func() {
		a.songMore = songMoreState{open: true, track: *tr, pid: pid}
	})
}

func (a *app) songMoreView(c *ui.Context) {
	d := &a.songMore
	if !d.open {
		return
	}
	p := a.pal
	tr, pid := d.track, d.pid
	w, _ := c.Size()
	ui.DialogBase(c.Key("song-more"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.42))
		// 对话框处理模态焦点和关闭，侧栏固定标题，较长的动作列表单独滚动。
		panel.Absolute().Top(10).Right(10).Bottom(10).Width(min(360, max(1, w-20))).
			Radius(16).Background(p.bg).Border(1, p.hairline).Clip().Label(tr.Name)
		ui.Row(c.Key("song-more-title")).Padding(14, 14, 12, 18).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, tr.Name).FontSize(18).FontWeight(700).MaxLines(2)
				if artists := tr.ArtistNames(); artists != "" {
					ui.Text(c, artists).FontSize(13).TextColor(p.muted).SingleLine()
				}
			})
			iconButton(c.Key("close"), iconX, 16, p.muted, T("Close")).OnClick(func() { d.open = false })
		})
		if panel.Dismissed() {
			return
		}
		ui.Scroll(c.Key("song-more-actions")).Grow(1).MinHeight(0).Padding(0, 12, 12, 12).Children(func() {
			a.songMoreActions(c, &tr, pid)
		})
	})
}

func (a *app) songMoreActions(c *ui.Context, tr *music.Track, pid string) {
	lib := a.trackLib(tr)
	group := func(label string, content func()) {
		ui.Column(c.Key(label)).Gap(1).Padding(9, 0, 4, 0).Children(func() {
			ui.Box(c).Height(1).Margin(0, 8, 5, 8).Background(a.pal.hairline)
			ui.Text(c, label).PaddingX(12).FontSize(11.5).FontWeight(600).TextColor(a.pal.muted)
			content()
		})
	}
	// 先关面板再执行，避免分享、下载等覆盖层叠在更多面板下面。
	run := func(action func()) {
		a.songMore.open = false
		action()
	}
	action := func(label string, icon *ui.SVG, disabled bool, fn func()) {
		a.shareAction(c, label, icon, disabled, false).Justify(ui.Start).OnClick(func() { run(fn) })
	}
	group(T("Playback"), func() {
		action(T("Play Next"), iconNext, tr.Unavailable || lib == nil, func() { a.playSongNext(tr, lib) })
	})
	if lib != nil && lib.can("similar") && tr.ShowID == "" {
		group(T("Discover"), func() {
			action(T("Similar Songs"), iconRadio, false, func() { a.openSimilar(lib, *tr) })
		})
	}
	if lib != nil && !lib.signedOut() {
		editing := pid != "" && lib == a.library && a.editable(pid) != nil
		if lib.can("addToPlaylist") || editing && (lib.can("removeFromPlaylist") || lib.can("movePlaylistTrack")) {
			group(T("Playlists"), func() {
				if lib.can("addToPlaylist") {
					action(T("Add to Playlist"), iconPlaylist, false, func() { a.openPlaylistPick(lib, pid, *tr) })
				}
				if editing && lib.can("removeFromPlaylist") {
					action(T("Remove from Playlist"), iconTrash, false, func() { a.removeFrom(lib, pid, tr) })
				}
				if editing && lib.can("movePlaylistTrack") {
					up, down := playlistTrackMoves(lib.playlists[pid], tr.ID)
					if up {
						action(T("Move Up"), iconUpDown, false, func() { a.moveTrack(lib, pid, tr, -1) })
					}
					if down {
						action(T("Move Down"), iconUpDown, false, func() { a.moveTrack(lib, pid, tr, 1) })
					}
				}
			})
		}
	}
	group(T("Share and Copy"), func() {
		if tr.ShowID == "" {
			action(T("Share Card…"), iconCopyImage, false, func() { a.openShare(*tr) })
		}
		action(T("Copy Title"), iconCopy, false, func() { copyText(tr.Name) })
		if names := tr.ArtistNames(); names != "" {
			action(T("Copy Title and Artists"), iconCopy, false, func() { copyText(tr.Name + " - " + names) })
		}
		if tr.URL != "" {
			action(T("Copy Link"), iconLink, false, func() { copyText(tr.URL) })
		}
	})
	if a.canDownload(tr) {
		group(T("Download"), func() {
			action(T("Download…"), iconDownload, false, func() { a.download(*tr) })
		})
	}
	if songHasLinks(tr, lib) {
		group(T("Go to"), func() {
			if tr.ShowID != "" && lib.can("show") {
				action(T("Go to Podcast"), iconPodcast, false, func() { a.openPage(route{page: pageShow, src: lib.id, id: tr.ShowID}) })
			}
			for _, ar := range tr.Artists {
				if ar.ID != "" && lib.can("artist") {
					action(Tf("Go to Artist: %s", ar.Name), iconUser, false, func() { a.openArtist(lib.id, ar.ID) })
				}
			}
			if tr.Album.ID != "" && lib.can("album") {
				action(Tf("Go to Album: %s", tr.Album.Name), iconAlbum, false, func() { a.openPage(route{page: pageAlbum, src: lib.id, id: tr.Album.ID}) })
			}
		})
	}
	if a.canSuggestPlaylist(lib) {
		group(T("AI"), func() {
			action(T("AI Add to Playlist…"), iconSparkles, false, func() { a.openAISuggestion(tr) })
		})
	}
}

func (a *app) playSongNext(tr *music.Track, lib *library) {
	next := *tr
	if next.Source == "" {
		next.Source = lib.id
	}
	a.pl.PlayNext(next)
}

func songHasLinks(tr *music.Track, lib *library) bool {
	if tr.Album.ID != "" && lib.can("album") || tr.ShowID != "" && lib.can("show") {
		return true
	}
	for _, ar := range tr.Artists {
		if ar.ID != "" && lib.can("artist") {
			return true
		}
	}
	return false
}

func (a *app) canSuggestPlaylist(lib *library) bool {
	return a.settings.AIEnabled && a.settings.AIBaseURL != "" && a.settings.AIModel != "" && lib.can("addToPlaylist")
}

// songItems builds the right-click menu of tr: copying its title, its title with its
// artists, or the link to its page, downloading it, opening its artists',
// album's or show's, and adding it to a playlist or taking it out of pid, the
// playlist it is listed in, if set; as far as its source can.
func (a *app) songItems(tr *music.Track, pid string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		lib := a.trackLib(tr)
		if m.Item(T("Play Next")).Disabled(tr.Unavailable || lib == nil).Chosen() {
			next := *tr
			if next.Source == "" {
				next.Source = lib.id
			}
			a.pl.PlayNext(next)
			return
		}
		// 相似歌曲属于歌曲自己，不属于播客单集；来源没有这个能力时不显示入口。
		if lib.can("similar") && tr.ShowID == "" && m.Item(T("Similar Songs")).Chosen() {
			a.openSimilar(lib, *tr)
			return
		}
		if tr.ShowID == "" && m.Item(T("Share Card…")).Chosen() {
			a.openShare(*tr)
		}
		if m.Item(T("Copy Title")).Chosen() {
			copyText(tr.Name)
		}
		if names := tr.ArtistNames(); names != "" && m.Item(T("Copy Title and Artists")).Chosen() {
			copyText(tr.Name + " - " + names)
		}
		if tr.URL != "" {
			m.Separator()
			if m.Item(T("Copy Link")).Chosen() {
				copyText(tr.URL)
			}
		}
		if a.canDownload(tr) {
			m.Separator()
			if m.Item(T("Download…")).Chosen() {
				a.download(*tr)
			}
		}
		// Its artists', album's and show's pages, those the source has.
		linked := tr.Album.ID != "" && lib.can("album") || tr.ShowID != "" && lib.can("show")
		for _, ar := range tr.Artists {
			linked = linked || ar.ID != "" && lib.can("artist")
		}
		if linked {
			m.Separator()
		}
		if tr.ShowID != "" && lib.can("show") && m.Item(T("Go to Podcast")).Chosen() {
			a.openPage(route{page: pageShow, src: lib.id, id: tr.ShowID})
		}
		for _, ar := range tr.Artists {
			if ar.ID != "" && lib.can("artist") && m.Item(Tf("Go to Artist: %s", ar.Name)).Chosen() {
				a.openArtist(lib.id, ar.ID)
			}
		}
		if tr.Album.ID != "" && lib.can("album") && m.Item(Tf("Go to Album: %s", tr.Album.Name)).Chosen() {
			a.openPage(route{page: pageAlbum, src: lib.id, id: tr.Album.ID})
		}
		if a.settings.AIEnabled && a.settings.AIBaseURL != "" && a.settings.AIModel != "" && lib.can("addToPlaylist") {
			m.Separator()
			if m.Item(T("AI Add to Playlist…")).Chosen() {
				a.openAISuggestion(tr)
			}
		}
		a.playlistItems(m, tr, pid)
	}
}
