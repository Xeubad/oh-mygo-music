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
	// 一条窄查找控件，不横贯整页；结果计数和收起的按钮在它右侧。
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
			if s.query != "" {
				x := ui.ButtonBase(c.Key("clear-page-search")).Size(22, 22).Center().Absolute().Right(4).Top(4).
					KeepFocus().FocusRing(false).Label(T("Clear Search"))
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
					s.query = ""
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
		if q != "" {
			count := Tf("%d / %d", len(*shown), len(tracks))
			if loading {
				count += " · " + T("Loading…")
			}
			ui.Text(c, count).FontSize(12).TextColor(p.muted).MarginStart(10).SingleLine()
		}
		done := ui.ButtonBase(c.Key("done-page-search")).Height(26).PaddingX(9).Radius(7).Center().
			FocusRing(false).Label(T("Done"))
		if done.Hovered() {
			done.Background(p.hover)
		}
		done.Children(func() { ui.Text(c, T("Done")).FontSize(12).TextColor(p.muted) })
		if done.Clicked() {
			a.closeLocalSearch()
		}
	})
}

// noMatchNote 是过滤后没有结果时的提示。
func (a *app) noMatchNote(c *ui.Context) {
	ui.Text(c, T("No songs match")).FontSize(13).TextColor(a.pal.muted).Padding(8, 12)
}
