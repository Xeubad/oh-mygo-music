package app

import (
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
)

// aiSearchEntry is the button that starts an AI search from a search page.
func (a *app) aiSearchEntry(c *ui.Context, query string) {
	if !a.aiReady() {
		return
	}
	ui.Row(c).Margin(0, 0, 14, 0).Children(func() {
		if ui.Button(c.Key("ai-search"), T("AI Search")).Height(28).PaddingX(12).Clicked() {
			a.startAISearch(query)
		}
	})
}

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
	if st.err == "" && st.stage == aiSearchDone && len(st.tracks) > 0 {
		a.trackRows(c, st.tracks, true, func(c *ui.Context) { a.aiSearchHeader(c, st) })
		return
	}
	a.scrollPage(c, func() {
		a.aiSearchHeader(c, st)
		a.aiSearchStatus(c, st)
	})
}

func (a *app) aiSearchHeader(c *ui.Context, st *aiSearchState) {
	sub := T("AI Search")
	if st.stage == aiSearchDone && len(st.tracks) > 0 {
		sub = Tf("AI Search · %s", i18n.Songs(len(st.tracks)))
	}
	a.heading(c, "“"+st.query+"”", sub)
	if len(st.keywords) == 0 {
		return
	}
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
