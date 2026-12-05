package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 歌单内搜索只过滤本页已经取到的歌曲，不请求音源；拼音索引与歌单选择面板
// 共用，歌名、艺人、专辑三个字段都参与匹配。

// localSearchState 是歌单页或喜欢页顶部的查找栏。key 记录这批关键词属于
// 哪个页面：离开同一页面再回来仍保留，切到另一个歌单就清空。open 是查找栏
// 是否展开，默认收起，页面顶部不占位置。
type localSearchState struct {
	key     string
	open    bool
	query   string
	applied string // 上一次用于过滤的关键词，变化时列表回到顶部
	box     ui.Handle

	// 歌单只载入了第一页时，可以按需再拉一页继续搜；noMore 由音源的
	// 回答或空页确定，避免按钮点了却不再前进。
	loadingMore bool
	moreErr     string
	noMore      bool
}

// localSearchKey 是当前页面在搜索状态里的身份；不在可搜索页面时为空。
func (a *app) localSearchKey() string {
	switch a.route.page {
	case pagePlaylist:
		return "playlist:" + a.route.src + ":" + a.route.id
	case pageLiked:
		return "liked:" + a.route.src
	}
	return ""
}

// localSearchFor returns the search of the page showing, forgetting another
// page's.
func (a *app) localSearchFor() *localSearchState {
	s := &a.localSearch
	if key := a.localSearchKey(); s.key != key {
		*s = localSearchState{key: key}
	}
	return s
}

// toggleLocalSearch shows or puts away the page's find bar.
func (a *app) toggleLocalSearch() {
	s := a.localSearchFor()
	if s.open {
		a.closeLocalSearch()
		return
	}
	s.open = true
}

func (a *app) closeLocalSearch() {
	s := &a.localSearch
	s.open, s.query, s.applied = false, "", ""
}

// filterTracks 返回 tracks 里与 query 匹配的歌；空查询返回原列表。
func filterTracks(query string, tracks []music.Track) []music.Track {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(words) == 0 {
		return tracks
	}
	var out []music.Track
	for _, tr := range tracks {
		if trackMatches(words, &tr) {
			out = append(out, tr)
		}
	}
	return out
}

// trackMatches 要求每个词都命中歌名、艺人或专辑之一，词可以分开输入，
// 如「zjl 晴天」。
func trackMatches(words []string, tr *music.Track) bool {
	for _, word := range words {
		if !textMatches(word, tr.Name) && !textMatches(word, tr.ArtistNames()) && !textMatches(word, tr.Album.Name) {
			return false
		}
	}
	return true
}

func textMatches(word, text string) bool {
	if text == "" {
		return false
	}
	if strings.Contains(strings.ToLower(text), word) {
		return true
	}
	return pinyinContains(text, word)
}

// pageSearchRow 画出固定的搜索栏，并把这一帧的过滤结果写进 shown。outer
// 负责留出页边距与标题栏高度。
func (a *app) pageSearchRow(c *ui.Context, tracks []music.Track, shown *[]music.Track, loading bool, placeholder string) {
	s := &a.localSearch
	p := a.pal
	// 一条窄查找控件，不横贯整页；框尾的 × 清空关键词，空时收起查找栏。
	ui.Row(c).Height(30).AlignItems(ui.Center).Children(func() {
		// 与插件页的搜索框同尺寸，页面之间保持一套控件。
		field := ui.Row(c).Width(240).Height(30).Shrink(1).MinWidth(160).Radius(8).AlignItems(ui.Stretch)
		switch {
		case c.Focused(s.box):
			field.Background(p.bg).Shadow(0, 0, 0, 3, p.accent.Alpha(0.25)).Border(1, p.accent.Alpha(0.6))
		case field.Hovered():
			field.Background(p.hover).Border(1, p.muted.Alpha(0.45))
		default:
			field.Background(p.hover).Border(1, p.hairline)
		}
		field.Children(func() {
			// 输入框让出左侧图标和右侧清除按钮的位置；展开时直接接收键盘。
			in := ui.TextInput(c.Key("page-search"), &s.query).Bind(&s.box).Grow(1).MinWidth(0).
				PaddingStart(29).PaddingEnd(28).Placeholder(placeholder).FontSize(13).
				Label(placeholder).AutoFocus()
			ui.Icon(c, iconSearch).Size(13, 13).TextColor(p.muted).Absolute().Left(9).Top(8.5).IgnoreInput(true)
			if in.Shortcut(0, ui.KeyEscape) {
				// 先清空关键词，再按一次收起查找栏。
				if strings.TrimSpace(s.query) != "" {
					s.query = ""
				} else {
					a.closeLocalSearch()
				}
			}
			label := T("Clear Search")
			if s.query == "" {
				label = T("Close Search")
			}
			x := ui.ButtonBase(c.Key("clear-page-search")).Size(22, 22).Center().Absolute().Right(4).Top(4).
				KeepFocus().FocusRing(false).Label(label)
			fill := p.faint
			if x.Hovered() {
				fill = p.muted
			}
			x.Children(func() {
				ui.Box(c).Size(14, 14).Radius(7).Center().Background(fill).Children(func() {
					ui.Icon(c, iconX).Size(8, 8).TextColor(p.bg)
				})
			})
			if x.Clicked() {
				if s.query != "" {
					s.query = ""
				} else {
					a.closeLocalSearch()
				}
			}
		})
		q := strings.TrimSpace(s.query)
		// 结果位置随行数变化，换了关键词就回到列表顶部。
		if q != s.applied {
			s.applied = q
			a.trackList.ScrollTo(0, ui.Start)
		}
		*shown = filterTracks(q, tracks)
		if loading {
			ui.Text(c, T("Loading…")).FontSize(12).TextColor(p.muted).MarginStart(12)
		}
	})
}

// noMatchState 是搜索没有结果时居中的空状态；副标题和按钮由调用者补。
func (a *app) noMatchState(c *ui.Context, more func()) {
	p := a.pal
	ui.Column(c).Padding(56, 24, 40, 24).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(44, 44).Radius(22).Background(p.hover).Center().Children(func() {
			ui.Icon(c, iconSearch).Size(17, 17).TextColor(p.muted)
		})
		ui.Text(c, T("No songs match")).FontSize(15).FontWeight(600)
		if more != nil {
			more()
		}
	})
}

// noMatchNote 是过滤后没有结果时的提示。
func (a *app) noMatchNote(c *ui.Context) {
	a.noMatchState(c, nil)
}

// searchMoreButton 是继续往后加载歌单的按钮；primary 用于空状态里的主行动。
func (a *app) searchMoreButton(c *ui.Context, pl *music.Playlist, s *localSearchState, primary bool) {
	if s.noMore || !a.library.can("playlistTracks") {
		return
	}
	p := a.pal
	label := T("Search More")
	if s.loadingMore {
		label = T("Searching…")
	}
	bg, fg := p.hover.Over(p.bg), p.text
	if primary {
		bg, fg = p.accent, p.onAccent
	}
	if pillButton(c.Key("search-more"), iconSearch, label, bg, fg).Clicked() && !s.loadingMore {
		a.loadMorePlaylistTracks(pl, s)
	}
}

// playlistNoMatch 是歌单过滤后没有结果时的空状态：说明还有没载入的歌，
// 音源支持分页时再给一个主按钮，让用户主动拉一页继续搜。
func (a *app) playlistNoMatch(c *ui.Context, pl *music.Playlist, s *localSearchState) {
	p := a.pal
	rest := pl.TrackCount - len(pl.Tracks)
	a.noMatchState(c, func() {
		if rest <= 0 {
			return
		}
		ui.Text(c, Tf("%d more songs are not loaded", rest)).FontSize(12.5).TextColor(p.muted)
		a.searchMoreButton(c, pl, s, true)
	})
}

// playlistSearchFoot 是歌单搜索结果的页脚：没有结果时给居中的空状态，
// 有结果时在列表末尾也留一个继续往后搜的入口。
func (a *app) playlistSearchFoot(c *ui.Context, pl *music.Playlist, s *localSearchState, tracks []music.Track) {
	if strings.TrimSpace(s.query) == "" {
		return
	}
	if len(tracks) == 0 {
		a.playlistNoMatch(c, pl, s)
	} else if rest := pl.TrackCount - len(pl.Tracks); rest > 0 && !s.noMore {
		p := a.pal
		ui.Row(c).Padding(16, 12, 20, 12).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, Tf("%d more songs are not loaded", rest)).FontSize(12).TextColor(p.muted)
			a.searchMoreButton(c, pl, s, false)
		})
	}
	if s.moreErr != "" {
		ui.Text(c, s.moreErr).FontSize(12).TextColor(a.pal.muted).AlignSelf(ui.Center).Padding(0, 24, 12, 24)
	}
}

// loadMorePlaylistTracks 拉歌单的下一批歌，追加进歌单缓存，查找栏这一帧
// 的过滤会自然带上它们。重复的 ID 丢掉，防音源 offset 不准时反复追加。
func (a *app) loadMorePlaylistTracks(pl *music.Playlist, s *localSearchState) {
	if s.loadingMore {
		return
	}
	lib := a.library
	pager, ok := lib.src.(music.PlaylistPager)
	if !ok || !lib.can("playlistTracks") {
		return
	}
	key := s.key
	offset := len(pl.Tracks)
	s.loadingMore, s.moreErr = true, ""
	epoch := lib.pageEpoch
	go func() {
		page, err := answered(pager.PlaylistTracks(pl.ID, offset))
		a.post(func() {
			// 换了页面或账号后，旧的一页不能写进新的歌单缓存。
			if !a.libraryCurrent(lib, epoch) || a.localSearch.key != key {
				return
			}
			s.loadingMore = false
			if err != nil {
				s.moreErr = a.problem(lib, err, T("Couldn't load more songs"), "Playlist")
				return
			}
			a.sourceResult(lib, "Playlist", nil)
			// 歌单可能刚被刷新换了指针，追加到当前缓存里的那一份。
			if cur := lib.playlists[pl.ID]; cur != nil {
				pl = cur
			}
			seen := make(map[string]bool, len(pl.Tracks)+len(page.Tracks))
			for _, tr := range pl.Tracks {
				seen[tr.ID] = true
			}
			for _, tr := range page.Tracks {
				if !seen[tr.ID] {
					seen[tr.ID] = true
					pl.Tracks = append(pl.Tracks, tr)
				}
			}
			s.noMore = !page.More || len(page.Tracks) == 0
		})
	}()
}
