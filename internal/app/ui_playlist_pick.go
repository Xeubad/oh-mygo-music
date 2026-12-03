package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// playlistPickState is the dialog that puts songs in one of the listener's
// playlists: searchable for a long list, which a submenu overflowed, and
// saying which playlists the songs are already in.
type playlistPickState struct {
	open   bool
	lib    *library
	tracks []music.Track
	pid    string // the playlist the songs are listed in, if any
	query  string
	box    ui.Handle
}

// openPlaylistPick asks which playlist to put tracks in.
func (a *app) openPlaylistPick(lib *library, pid string, tracks ...music.Track) {
	if lib == nil || len(tracks) == 0 || !lib.can("addToPlaylist") {
		return
	}
	a.playlistPick = playlistPickState{open: true, lib: lib, pid: pid, tracks: slices.Clone(tracks)}
}

// playlistPickChoices are the playlists the dialog offers: the listener's own,
// without the fixed ones a source keeps itself.
func playlistPickChoices(lib *library) []music.Playlist {
	return slices.DeleteFunc(slices.Clone(lib.mine), func(pl music.Playlist) bool { return pl.Fixed })
}

// playlistHasTracks reports whether pl is known to hold all of tracks. Only a
// playlist loaded in this session knows: the source has no query for it, so
// playlists not visited yet show no mark rather than a wrong one.
func playlistHasTracks(lib *library, pl music.Playlist, tracks []music.Track) bool {
	loaded := lib.playlists[pl.ID]
	if loaded == nil || len(tracks) == 0 {
		return false
	}
	for _, tr := range tracks {
		if !slices.ContainsFunc(loaded.Tracks, func(t music.Track) bool { return t.ID == tr.ID }) {
			return false
		}
	}
	return true
}

func (a *app) playlistPickView(c *ui.Context) {
	d := &a.playlistPick
	if !d.open {
		return
	}
	lib := d.lib
	if lib == nil || !a.pluginEnabled(lib) {
		d.open = false // 来源被停用或移除后，不再往它写
		return
	}
	p := a.pal
	ui.DialogBase(c.Key("playlist-pick"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		w, h := c.Size()
		// 深色下内容底与遮罩几乎同色，用侧栏底色把面板托起来。
		surface := p.bg
		if p.dark {
			surface = p.sidebar
		}
		panel.Width(min(420, max(1, w-40))).Padding(18).Gap(12).Radius(18).
			Background(surface).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		ui.Row(c.Key("title")).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("Add to Playlist")).FontSize(16).FontWeight(700).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			iconButton(c.Key("close"), iconX, 16, p.muted, T("Close")).OnClick(func() { d.open = false })
		})
		ui.TextInput(c.Key("search"), &d.query).Bind(&d.box).Placeholder(T("Search Playlists")).
			Label(T("Search Playlists")).FontSize(13)
		query := strings.ToLower(strings.TrimSpace(d.query))
		shown := 0
		ui.Scroll(c.Key("playlists")).Height(float32(min(360, max(160, h-260)))).Children(func() {
			if lib.can("createPlaylist") && lib == a.library && len(d.tracks) == 1 &&
				(query == "" || settingsMatch(query, T("New Playlist…"))) {
				shown++
				if a.playlistPickRow(c, p, "new", iconPlus, T("New Playlist…"), "", false) {
					tr := d.tracks[0]
					d.open = false
					a.newPlaylist(&tr)
				}
			}
			for _, pl := range playlistPickChoices(lib) {
				if query != "" && !settingsMatch(query, pl.Name) {
					continue
				}
				shown++
				added := pl.ID == d.pid || playlistHasTracks(lib, pl, d.tracks)
				note := ""
				if pl.TrackCount > 0 {
					note = Tf("%d songs", pl.TrackCount)
				}
				if a.playlistPickRow(c, p, pl.ID, iconPlaylist, pl.Name, note, added) {
					pid := pl.ID
					tracks := slices.Clone(d.tracks)
					d.open = false
					if len(tracks) == 1 {
						a.addTo(lib, pid, &tracks[0])
					} else {
						a.batchPlaylistTracks(lib, pid, tracks, false)
					}
				}
			}
			if shown == 0 {
				ui.Text(c, T("No playlists match")).FontSize(13).TextColor(p.muted).Padding(8, 10)
			}
		})
	})
}

// playlistPickRow draws one choice of the dialog; it reports a click on one
// the songs aren't in yet.
func (a *app) playlistPickRow(c *ui.Context, p palette, key string, glyph *ui.SVG, label, note string, added bool) bool {
	b := ui.ButtonBase(c.Key("pick-" + key)).Height(40).Radius(8).PaddingX(10).Gap(10).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(label).Disabled(added)
	if b.Hovered() && !added {
		b.Background(p.hover)
	}
	color := p.muted
	b.Children(func() {
		ui.Icon(c, glyph).Size(15, 15).TextColor(color)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, label).FontSize(13).FontWeight(500).SingleLine()
			if note != "" {
				ui.Text(c, note).FontSize(11).TextColor(p.muted).SingleLine()
			}
		})
		if added {
			ui.Icon(c, iconCheck).Size(14, 14).TextColor(p.accent)
			ui.Text(c, T("Added")).FontSize(11.5).TextColor(p.accent)
		}
	})
	return !added && b.Clicked()
}
