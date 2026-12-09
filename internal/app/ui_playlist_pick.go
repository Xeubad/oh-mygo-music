package app

import (
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/mozillazg/go-pinyin"

	"mygo-music/internal/music"
)

// 歌单搜索与歌单内搜索都接受拼音：名字转成无声调全拼和首字母串，输入任意
// 一段都能匹配，「hcj」「hongchenkezhan」都能搜到「红尘客栈」。转换结果按
// 名字缓存。
var pinyinIndexes sync.Map // map[string][2]string

func pinyinIndex(name string) (full, initials string) {
	if v, ok := pinyinIndexes.Load(name); ok {
		p := v.([2]string)
		return p[0], p[1]
	}
	var fullBuilder, initialsBuilder strings.Builder
	for _, syllable := range pinyin.LazyPinyin(name, pinyin.NewArgs()) {
		fullBuilder.WriteString(syllable)
		if r := []rune(syllable); len(r) > 0 {
			initialsBuilder.WriteRune(r[0])
		}
	}
	p := [2]string{strings.ToLower(fullBuilder.String()), strings.ToLower(initialsBuilder.String())}
	pinyinIndexes.Store(name, p)
	return p[0], p[1]
}

// pinyinContains reports whether word is part of text's pinyin, run together
// or by initials.
func pinyinContains(text, word string) bool {
	full, initials := pinyinIndex(text)
	return strings.Contains(full, word) || strings.Contains(initials, word)
}

func playlistMatch(query, name string) bool {
	if settingsMatch(query, name) {
		return true
	}
	q := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(query), " ", ""))
	if q == "" {
		return true
	}
	return pinyinContains(name, q)
}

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

// playlistPickChoices are the playlists the dialog offers for query: the listener's
// own, without the fixed ones a source keeps itself, matching by name or pinyin.
func playlistPickChoices(lib *library, query string) []music.Playlist {
	var choices []music.Playlist
	for _, pl := range lib.mine {
		if pl.Fixed {
			continue
		}
		if query != "" && !playlistMatch(query, pl.Name) {
			continue
		}
		choices = append(choices, pl)
	}
	return choices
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
		panel.Width(min(520, max(1, w-40))).Padding(18).Gap(12).Radius(18).
			Background(surface).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		ui.Row(c.Key("title")).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("Add to Playlist")).FontSize(16).FontWeight(700).Grow(1).Shrink(1).MinWidth(0).SingleLine()
			iconButton(c.Key("close"), iconX, 16, p.muted, T("Close")).OnClick(func() { d.open = false })
		})
		ui.TextInput(c.Key("search"), &d.query).Bind(&d.box).Placeholder(T("Search Playlists")).
			Label(T("Search Playlists")).FontSize(13)
		query := strings.ToLower(strings.TrimSpace(d.query))
		shown := 0
		ui.Scroll(c.Key("playlists")).Height(float32(min(520, max(220, h-240)))).Children(func() {
			if lib.can("createPlaylist") && lib == a.library && len(d.tracks) == 1 &&
				(query == "" || playlistMatch(query, T("New Playlist…"))) {
				shown++
				if a.playlistPickRow(c, p, "new", iconPlus, "", T("New Playlist…"), "", false) {
					tr := d.tracks[0]
					d.open = false
					a.newPlaylist(&tr)
				}
			}
			for _, pl := range playlistPickChoices(lib, query) {
				shown++
				added := pl.ID == d.pid || playlistHasTracks(lib, pl, d.tracks)
				note := ""
				if pl.TrackCount > 0 {
					note = Tf("%d songs", pl.TrackCount)
				}
				if a.playlistPickRow(c, p, pl.ID, iconPlaylist, pl.ImageURL, pl.Name, note, added) {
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
// the songs aren't in yet. A playlist shows its cover, the row taller for it.
func (a *app) playlistPickRow(c *ui.Context, p palette, key string, glyph *ui.SVG, imageURL, label, note string, added bool) bool {
	b := ui.ButtonBase(c.Key("pick-" + key)).Height(56).Radius(10).PaddingX(12).Gap(12).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(label).Disabled(added)
	if b.Hovered() && !added {
		b.Background(p.hover)
	}
	color := p.muted
	b.Children(func() {
		if imageURL != "" {
			a.cover(c, imageURL, 96, 40, 8).Shrink(0)
		} else {
			ui.Box(c).Size(40, 40).Radius(8).Background(p.hover).Center().Children(func() {
				ui.Icon(c, glyph).Size(16, 16).TextColor(color)
			})
		}
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, label).FontSize(13.5).FontWeight(500).SingleLine()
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
