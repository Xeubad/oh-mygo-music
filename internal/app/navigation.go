package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

const pagePositionLimit = 32

// trackList is the list of the page showing, which the app scrolls and
// reads without knowing the type of its rows.
type trackList interface {
	ScrollTo(i int, align s.Alignment, a ...ui.Animation)
	Visible() (first, last int)
}

// pagePosition is where a page was left. A page's list is made again each
// build, so it is the scroll state it is bound to that keeps its place, as
// the row that had the focus keeps it.
type pagePosition struct {
	page      pageIdentity
	scroll    *ui.ScrollState
	focus     trackRowFocus
	artistTab int
}

type pageIdentity struct {
	route
	owner    *library
	listener string
}

func (a *app) currentPageIdentity() pageIdentity {
	lib := a.libOf(a.route.src)
	if lib == nil {
		return pageIdentity{route: a.route}
	}
	return pageIdentity{a.route, lib, lib.listener()}
}

func (a *app) restorePagePosition() {
	page := a.currentPageIdentity()
	if a.scrolled == page {
		return
	}
	next := pagePosition{page: page, artistTab: -1}
	for index, position := range a.positions {
		if position.page == page {
			next = position
			a.positions = slices.Delete(a.positions, index, index+1)
			break
		}
	}
	if lib := a.libOf(a.scrolled.src); lib != nil && lib == a.scrolled.owner && lib.listener() == a.scrolled.listener {
		focus := a.pageFocus
		focus.restore = false
		if focus.valid && len(a.rowKeys.keys) > 0 && a.trackList != nil {
			first, last := a.trackList.Visible()
			row := slices.Index(a.rowKeys.keys, focus.key) + 1
			focus.restore = row > 0 && row >= first && row <= last
		}
		// 当前页单独持有状态，历史只保留最近使用的有限页面，不落盘保存浏览历史。
		if len(a.positions) >= pagePositionLimit-1 {
			a.positions = slices.Delete(a.positions, 0, 1)
		}
		a.positions = append(a.positions, pagePosition{
			page: a.scrolled, scroll: a.pageScroll,
			focus: focus, artistTab: a.artistTab,
		})
	}
	// 列表每次构建时重新绑定到页面自己的滚动状态，历史里只留状态。
	if next.scroll == nil {
		// 新页面拥有独立的滚动位置，回退时沿用之前绑定的状态。
		next.scroll = ui.NewScrollState()
	}
	a.pageScroll, a.scrolled = next.scroll, page
	a.rowKeys = trackRowKeys{}
	a.pageFocus = next.focus
	a.artistTab, a.restoreArtistTab = next.artistTab, next.artistTab >= 0
}

func (a *app) discardPagePositions(lib *library) {
	a.positions = slices.DeleteFunc(a.positions, func(position pagePosition) bool { return position.page.owner == lib })
	if a.scrolled.owner == lib {
		// 延迟到 content 再换状态，避免在列表头的操作里重置仍在构建的列表。
		a.scrolled = pageIdentity{}
	}
}

func (a *app) resetPagePosition(r route) {
	a.positions = slices.DeleteFunc(a.positions, func(position pagePosition) bool { return position.page.route == r })
	if a.scrolled.route == r {
		a.scrolled = pageIdentity{}
	}
}

type trackRowKey struct {
	source, id string
	occurrence int
}

type trackRowFocus struct {
	key     trackRowKey
	valid   bool
	restore bool
}

func (a *app) trackFocus(row ui.Element, tracks []music.Track, index int) {
	if !sameList(a.rowKeys.tracks, tracks) {
		return
	}
	focus := &a.pageFocus
	key := a.rowKeys.keys[index]
	// 专辑或歌手链接也属于当前行，返回时让回车继续播放这首歌。
	ui.Watch(row.FocusWithin, func(focused, _ bool) {
		if !focused {
			return
		}
		focus.key = key
		focus.valid = true
		focus.restore = false
	})
	if focus.restore && focus.valid && focus.key == key {
		row.AutoFocus(ui.FocusOptions{PreventScroll: true})
		focus.restore = false
	}
}

type trackRowKeys struct {
	tracks []music.Track
	keys   []trackRowKey
}

func (keys *trackRowKeys) update(tracks []music.Track) {
	if sameList(keys.tracks, tracks) {
		return
	}
	keys.tracks = tracks
	keys.keys = make([]trackRowKey, len(tracks))
	counts := make(map[[2]string]int, len(tracks))
	for index, track := range tracks {
		identity := [2]string{track.Source, track.ID}
		// 同曲重复出现仍是不同位置；不同来源的同名 ID 也不能合成一个锚点。
		keys.keys[index] = trackRowKey{track.Source, track.ID, counts[identity]}
		counts[identity]++
	}
}
