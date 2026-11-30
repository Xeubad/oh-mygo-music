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
		if st.err == "" && st.stage == aiSearchDone && len(st.tracks) > 0 {
			// 成功后让位给结果，过程区不与来源筛选争夺空间。
			a.heading(c, "“"+st.query+"”", Tf("AI Search · %s", i18n.Songs(len(st.tracks))))
			if len(st.keywords) > 0 {
				a.aiKeywords(c, st.keywords).Margin(0, 0, 14, 0)
			}
			a.aiSourceChips(c, st)
			a.aiSearchSources(c, st)
			return
		}
		a.heading(c, "“"+st.query+"”", T("AI Search"))
		a.aiSearchStatus(c, st)
	})
}

func (a *app) aiKeywords(c *ui.Context, keywords []string) ui.Element {
	return ui.Row(c).Wrap().Gap(8).Children(func() {
		for _, k := range keywords {
			ui.Box(c).Height(26).MaxWidthPercent(100).PaddingX(11).Radius(999).Center().
				Background(a.pal.hover).Border(1, a.pal.hairline).Children(func() {
				ui.Text(c, k).FontSize(12).TextColor(a.pal.muted).SingleLine().MinWidth(0)
			})
		}
	})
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

type aiStepState int

const (
	aiStepPending aiStepState = iota
	aiStepActive
	aiStepComplete
	aiStepStopped
)

// 各来源可以同时搜歌单和取曲目；排队的备选来源并不一定会用到，不能算作正在搜索。
func (st *aiSearchState) processSteps() (understand, search, collect aiStepState) {
	if st.err != "" {
		return aiStepStopped, aiStepPending, aiStepPending
	}
	if st.stage == aiSearchThinking {
		return aiStepActive, aiStepPending, aiStepPending
	}
	var searching, expanding bool
	for _, src := range st.sources {
		switch src.phase {
		case aiSourceSearching:
			searching = true
		case aiSourceExpanding:
			search = aiStepComplete
			expanding = expanding || len(src.playlists) > 0
		case aiSourceDone:
			search = aiStepComplete
			if src.tracks > 0 {
				collect = aiStepComplete
			}
		}
	}
	if st.stage == aiSearchDone {
		// 过程只在空结果时保留；超时可能留下未完成的来源，不能继续动画或打勾。
		if searching || search == aiStepPending {
			search = aiStepStopped
		}
		return aiStepComplete, search, aiStepStopped
	}
	if searching || search == aiStepPending && len(st.sources) > 0 {
		search = aiStepActive
	}
	if expanding {
		collect = aiStepActive
	}
	return aiStepComplete, search, collect
}

func (a *app) aiSearchStatus(c *ui.Context, st *aiSearchState) {
	p := a.pal
	understand, search, collect := st.processSteps()
	ui.Column(c).MaxWidth(540).Padding(14, 18).Radius(12).Border(1, p.hairline).Margin(2, 0, 14, 0).Children(func() {
		a.aiProcessStep(c, T("Understand the description"), understand, false, func() {
			switch {
			case st.err != "":
				ui.Text(c, T("AI search failed")+": "+st.err).FontSize(13).TextColor(p.muted)
				if ui.Button(c.Key("ai-retry"), T("Retry")).AlignSelf(ui.Start).Height(26).PaddingX(12).Clicked() {
					a.startAISearch(st.query)
				}
			case st.stage == aiSearchThinking:
				ui.Text(c, T("Turning your description into search terms…")).FontSize(13).TextColor(p.muted)
			case len(st.keywords) > 0:
				a.aiKeywords(c, st.keywords)
			}
		})
		a.aiProcessStep(c, T("Search playlists"), search, false, func() {
			if st.stage == aiSearchThinking || st.err != "" {
				return
			}
			for _, src := range st.sources {
				status := T("No playlists")
				active := src.phase == aiSourceSearching && st.stage != aiSearchDone
				switch {
				case active:
					status = T("Searching playlists…")
				case src.phase == aiSourceSearching:
					status = T("Search stopped")
				case src.phase == aiSourceQueued && st.stage == aiSearchDone:
					status = T("Not searched")
				case src.phase == aiSourceQueued:
					status = T("Waiting")
				case len(src.playlists) > 0:
					status = aiPlaylistCount(len(src.playlists))
				}
				a.aiProgressSource(c, src.id, status, active)
			}
		})
		a.aiProcessStep(c, T("Collect tracks"), collect, true, func() {
			for _, src := range st.sources {
				if len(src.playlists) == 0 {
					continue
				}
				active := src.phase == aiSourceExpanding && st.stage != aiSearchDone
				status := i18n.Songs(src.tracks)
				if active {
					status = T("Expanding playlists…")
				}
				a.aiProgressSource(c, src.id, status, active)
				for _, pl := range src.playlists {
					ui.Row(c).PaddingX(12).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconPlaylist).Size(14, 14).Shrink(0).TextColor(p.muted)
						ui.Text(c, pl.Name).FontSize(12).TextColor(p.muted).SingleLine().Shrink(1).MinWidth(0)
					})
				}
			}
			if st.stage == aiSearchDone {
				ui.Text(c, T("Nothing found")).FontSize(13).TextColor(p.muted)
			}
		})
	})
}

func aiPlaylistCount(n int) string {
	if n == 1 {
		return T("1 playlist")
	}
	return Tf("%d playlists", n)
}

func (a *app) aiProgressSource(c *ui.Context, id, status string, active bool) {
	name := id
	if lib := a.libOf(id); lib != nil {
		name = lib.name()
	}
	p := a.pal
	dot := p.faint
	if active {
		dot = p.accent
	}
	ui.Row(c.Key(id)).Gap(8).Height(26).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(5, 5).Radius(3).Shrink(0).Background(dot)
		ui.Text(c, name).FontSize(13).FontWeight(600).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		ui.Text(c, status).FontSize(12).TextColor(p.muted).SingleLine().Shrink(0)
	})
}

func (a *app) aiProcessStep(c *ui.Context, title string, state aiStepState, last bool, detail func()) {
	p := a.pal
	ui.Row(c).Gap(10).AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(24).Shrink(0).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(24, 26).Center().Children(func() {
				switch state {
				case aiStepActive:
					// 原生指示器只在下一格到时重绘，不重建布局；减少动态效果时完全静止。
					if !c.Preferences().ReduceMotion {
						ui.Spinner(c).Size(19, 19).TextColor(p.accent).Label(T("In progress"))
					} else {
						ui.Box(c).Size(12, 12).Radius(6).Background(p.accent)
					}
				case aiStepComplete:
					ui.Box(c).Size(19, 19).Radius(10).Center().Background(p.hover).Children(func() {
						ui.Icon(c, iconCheck).Size(14, 14).TextColor(p.text)
					})
				case aiStepStopped:
					ui.Box(c).Size(12, 3).Radius(2).Background(p.muted)
				default:
					ui.Box(c).Size(10, 10).Radius(5).Border(1, p.faint)
				}
			})
			if !last {
				ui.Box(c).Width(1).Grow(1).Background(p.hairline)
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Basis(0).Gap(4).Padding(0, 0, 14, 0).Children(func() {
			color := p.text
			if state == aiStepPending {
				color = p.muted
			}
			ui.Row(c).Height(26).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Text(c, title).FontSize(15).FontWeight(650).TextColor(color)
				if state == aiStepActive {
					ui.Text(c, T("In progress")).FontSize(11).FontWeight(600).TextColor(p.accent)
				}
			})
			detail()
		})
	})
}
