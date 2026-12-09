package app

import (
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 固定探索行的文字区可容纳两行标题和一行说明，不让某张短标题改变整页容量。
func modeRowHeight(width float32, cols int) float32 {
	const captionHeight = 68
	return max(1, (width-20*float32(cols-1))/float32(cols)) + captionHeight
}

// listeningModes 只接管已知的常用/探索组合；插件新增其他内容时交回通用浏览页，不丢区块。
func (a *app) listeningModes(c *ui.Context, d *browseData) bool {
	common, explore := -1, -1
	for i, sec := range d.page.Sections {
		if len(sec.Tracks)+len(sec.Albums)+len(sec.Artists)+len(sec.Shows) != 0 {
			return false
		}
		switch {
		case sec.OneRow && !sec.Pager && i == 0 && len(sec.Playlists)+len(sec.Links) == 0:
			common = i
		case sec.Pager && explore == -1:
			explore = i
		default:
			return false
		}
	}
	cols := a.columns(c, 156)
	top, bottom := a.insets(c)
	_, height := c.Size()
	width := a.pageWidth(c)
	cardHeight := modeRowHeight(width, cols)
	room := height - top - bottom - 2*pageGap - d.headingHeight
	rows := 1
	if d.headingHeight > 0 {
		rows = max(1, int((room+modeRowGap)/(cardHeight+modeRowGap)))
	}
	capacity := cols * rows
	// 极矮窗口改为纵向滚动，裁切边界始终在播放栏上方。
	ui.Scroll(c.Key(a.route)).TrackScroll(&a.pageScroll).Grow(1).Margin(top, 0, bottom, 0).
		Padding(pageGap, pagePad-12, pageGap, pagePad-12).Children(func() {
		heading := ui.Column(c).Shrink(0)
		if explore >= 0 {
			ps := a.pagerOf(a.library, a.route.id, explore, &d.page.Sections[explore])
			ps.reflow(width, capacity)
			// 测量内容高度而不是屏幕 Y，滚动不会额外增加页容量。尺寸稳定后不再请求帧。
			view := c.Services()
			heading.Draw(func(_ *ui.Painter, r ui.Rect) {
				if r.H != d.headingHeight {
					d.headingHeight = r.H
					view.Invalidate()
				}
			})
		}
		heading.Children(func() {
			ui.Column(c).PaddingX(12).Children(func() { a.browseHeader(c, d.page) })
			if common >= 0 {
				a.commonModes(c.Key("common"), d, &d.page.Sections[common], cols)
			}
			if explore >= 0 {
				a.browseTitle(c, a.route.id, explore, capacity, &d.page.Sections[explore], common < 0)
			}
		})
		if explore >= 0 {
			a.cardPager(c, a.route.id, explore, cols, capacity, &d.page.Sections[explore])
		}
	})
	return true
}

func (a *app) commonModes(c *ui.Context, d *browseData, sec *music.Section, cols int) {
	stations := sec.Stations
	var full *browseData
	if page := sec.MorePage; page != "" {
		// 与「查看全部」共享本音源的页面缓存与在途请求；MorePage 是完整目录，不是可追加的 NextPage。
		full = a.library.browses[page]
		if full == nil || (full.err == "" && full.at.Before(d.at)) {
			a.loadBrowse(a.library, page, false)
			full = a.library.browses[page]
		}
		if full.page != nil {
			var all []music.Station
			for _, group := range full.page.Sections {
				if len(all) == 0 {
					all = group.Stations
				} else if len(group.Stations) != 0 {
					all = append(all[:len(all):len(all)], group.Stations...)
				}
			}
			if len(all) != 0 {
				stations = all
			}
		}
	}
	pages := max(1, (len(stations)+cols-1)/cols)
	at := min(d.commonFirst/cols, pages-1)
	a.browseHeading(c, sec, 0, func() {
		if full != nil && full.err != "" {
			if ui.Button(c.Key("retry"), T("Retry")).Clicked() {
				a.loadBrowse(a.library, sec.MorePage, true)
			}
		}
		if pages > 1 || full != nil {
			a.pageArrows(c, sec.Title+" · ", at, pages, "", at+1 < pages, func(dir int) {
				d.commonFirst = (at + dir) * cols
			})
		}
	})
	from := at * cols
	ui.Grid(c).Columns(cols).GapX(20).Margin(0, 12).Children(func() {
		for i := from; i < min(from+cols, len(stations)); i++ {
			a.stationCard(c.Key(stations[i].ID), &stations[i])
		}
	})
}
