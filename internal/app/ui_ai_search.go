package app

import (
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// aiSearchPage shows one AI search: the terms it understood, then the tracks
// the sources actually returned.
func (a *app) aiSearchPage(c *ui.Context) {
	st := a.aiSearch
	if st == nil || st.query != a.route.query {
		// 直接进入页面（比如从历史回来）而没有运行中的搜索时，给出起点。
		a.scrollPage(c, func() {
			a.heading(c, "“"+a.route.query+"”", T("AI Search"))
			ui.Text(c, T("Start it from a search page.")).FontSize(13).TextColor(a.pal.muted)
		})
		return
	}
	a.scrollPage(c, func() {
		a.aiSearchHeader(c, st)
		if st.err == "" && st.stage == aiSearchDone && len(st.tracks) > 0 {
			// 结果是多源凑出来的，按来源分组并可按来源筛选，不摊成一条列表。
			a.aiSearchSources(c, st)
			return
		}
		a.aiSearchStatus(c, st)
	})
}

func (a *app) aiSearchHeader(c *ui.Context, st *aiSearchState) {
	sub := T("AI Search")
	if st.stage == aiSearchDone && len(st.tracks) > 0 {
		sub = Tf("AI Search · %s", i18n.Songs(len(st.tracks)))
	}
	a.heading(c, "“"+st.query+"”", sub)
	if len(st.keywords) > 0 {
		ui.Row(c).Wrap().Gap(8).Margin(0, 0, 14, 0).Children(func() {
			for _, k := range st.keywords {
				chip := ui.Box(c).Height(26).PaddingX(11).Radius(999).Center().
					Background(a.pal.hover).Border(1, a.pal.hairline)
				chip.Children(func() {
					ui.Text(c, k).FontSize(12).TextColor(a.pal.muted).SingleLine()
				})
			}
		})
	}
	if st.stage == aiSearchDone && len(st.tracks) > 0 {
		a.aiSourceChips(c, st)
	}
}

// aiSourceIDs lists the sources the tracks came from, in the order they first
// appear: the current source's own results come first.
func (a *app) aiSourceIDs(st *aiSearchState) []string {
	var ids []string
	seen := map[string]bool{}
	for _, t := range st.tracks {
		id := t.Source
		if id == "" {
			id = a.id
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

// aiSourceChips filter the answer by the source each track came from.
func (a *app) aiSourceChips(c *ui.Context, st *aiSearchState) {
	ui.Row(c).Wrap().Gap(8).Margin(0, 0, 14, 0).Children(func() {
		if a.sourceChip(c, "ai-source:", T("All"), st.filter == "") {
			st.filter = ""
		}
		for _, id := range a.aiSourceIDs(st) {
			name := id
			if lib := a.libOf(id); lib != nil {
				name = lib.name()
			}
			if a.sourceChip(c, "ai-source:"+id, name, st.filter == id) {
				st.filter = id
			}
		}
	})
}

// aiSearchSources puts each source's tracks under its name, the way the
// cross-source search page does, so a source's share of the answer stays
// visible.
func (a *app) aiSearchSources(c *ui.Context, st *aiSearchState) {
	p := a.pal
	for _, id := range a.aiSourceIDs(st) {
		if st.filter != "" && st.filter != id {
			continue
		}
		var tracks []music.Track
		for _, t := range st.tracks {
			src := t.Source
			if src == "" {
				src = a.id
			}
			if src == id {
				tracks = append(tracks, t)
			}
		}
		name := id
		if lib := a.libOf(id); lib != nil {
			name = lib.name()
		}
		ui.Column(c).Margin(0, 0, 20, 0).Children(func() {
			ui.Row(c).Height(30).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, name).FontSize(13).FontWeight(700)
				ui.Text(c, i18n.Songs(len(tracks))).FontSize(12).TextColor(p.muted)
			})
			for i := range tracks {
				a.trackRow(c, tracks, i, true, "")
			}
		})
	}
}

func (a *app) aiSearchStatus(c *ui.Context, st *aiSearchState) {
	p := a.pal
	row := func(text string) {
		ui.Row(c).Margin(2, 12, 10, 12).Children(func() {
			ui.Text(c, text).FontSize(13).TextColor(p.muted)
		})
	}
	switch {
	case st.err != "":
		row(T("AI search failed") + ": " + st.err)
		ui.Row(c).Margin(2, 0, 10, 12).Children(func() {
			if ui.Button(c.Key("ai-retry"), T("Retry")).Height(26).PaddingX(12).Clicked() {
				a.startAISearch(st.query)
			}
		})
	case st.stage == aiSearchThinking:
		row(T("Understanding the request…"))
	case st.stage == aiSearchSearching:
		row(T("Searching playlists across sources…"))
	default:
		row(T("Nothing found"))
	}
}
