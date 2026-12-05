package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 圆形入口无论有无封面都按列分行、可点击跳转，OneRow 只展示首行入口。
func TestBrowseCircleLinksOpenPages(t *testing.T) {
	links := []music.Link{
		{Title: "每日推荐", Page: "daily", ImageURL: "fixture-cover"},
		{Title: "排行榜", Page: "charts"},
		{Title: "歌单广场", Page: "playlists", ImageURL: "fixture-cover"},
		{Title: "新歌速递", Page: "new-tracks"},
		{Title: "新碟上架", Page: "new-albums", ImageURL: "fixture-cover"},
		{Title: "电台", Page: "stations"},
		{Title: "播客", Page: "shows", ImageURL: "fixture-cover"},
		{Title: "云盘", Page: "cloud"},
	}
	const cols = 5
	for _, oneRow := range []bool{false, true} {
		page := &music.Browse{Sections: []music.Section{{Circles: true, OneRow: oneRow, Links: links}}}
		rows := browseLayout(page, "", cols, cols)
		wantRows := 2
		if oneRow {
			wantRows = 1
		}
		if len(rows) != wantRows {
			t.Fatalf("OneRow=%v: 行数为 %d，期望 %d", oneRow, len(rows), wantRows)
		}
		for i, row := range rows {
			if row != (browseRow{rowLinks, 0, i * cols, min((i+1)*cols, len(links))}) {
				t.Fatalf("OneRow=%v: 第 %d 行为 %+v", oneRow, i+1, row)
			}
		}
	}
	for i, link := range links {
		t.Run(link.Title, func(t *testing.T) {
			a, ch, asked := browseApp()
			a.home = &music.Browse{Sections: []music.Section{{Circles: true, Links: links}}}
			giveCover(a, "fixture-cover", coverImage(ui.RGB(20, 30, 40), ui.RGB(60, 70, 80)))
			tt := ui.NewTester(a.view, 1200, 1000)
			tt.Frame()
			if i == 0 {
				if dir := os.Getenv("MM_FRAMES"); dir != "" {
					if err := os.MkdirAll(dir, 0o755); err != nil {
						t.Fatal(err)
					}
					settled(tt)
					saveFrame(t, dir, "browse-circle-links.png", tt.Image())
				}
			}
			if err := tt.Click(link.Title); err != nil {
				t.Fatal(err)
			}
			if a.route != (route{page: pageBrowse, src: "fake", id: link.Page}) {
				t.Fatalf("点击 %s 后路由为 %+v", link.Title, a.route)
			}
			if page := wait(t, asked, "the linked page"); page != link.Page {
				t.Fatalf("音源收到 %q，期望 %q", page, link.Page)
			}
			runPost(t, ch)
		})
	}
}

// 筛选项和无图入口都能从紧凑按钮跳转，同组的有图链接仍使用封面卡片。
func TestBrowseFiltersAndLinksOpenPages(t *testing.T) {
	for _, tc := range []struct{ label, page string }{
		{"华语", "albums:ZH:0"}, {"云盘", "cloud:0"}, {"每日推荐", "daily"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			a, ch, asked := browseApp()
			a.home = &music.Browse{Sections: []music.Section{{
				Title:   "发现",
				Filters: []music.Link{{Title: "全部", Page: "albums:ALL:0", Active: true}, {Title: "华语", Page: "albums:ZH:0"}},
				Links:   []music.Link{{Title: "云盘", Page: "cloud:0"}, {Title: "每日推荐", Page: "daily", ImageURL: "fixture-cover"}},
			}}}
			giveCover(a, "fixture-cover", coverImage(ui.RGB(20, 30, 40), ui.RGB(60, 70, 80)))
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			filter, hasFilter := tt.Find("华语")
			entry, hasEntry := tt.Find("云盘")
			card, hasCard := tt.Find("每日推荐")
			if !hasFilter || !hasEntry || !hasCard || card.H <= 2*max(filter.H, entry.H) {
				t.Fatalf("筛选项 %v，无图入口 %v，封面卡片 %v", filter, entry, card)
			}
			if err := tt.Click(tc.label); err != nil {
				t.Fatal(err)
			}
			if a.route != (route{page: pageBrowse, src: "fake", id: tc.page}) {
				t.Fatalf("点击 %s 后路由为 %+v", tc.label, a.route)
			}
			if page := wait(t, asked, "the linked page"); page != tc.page {
				t.Fatalf("音源收到 %q，期望 %q", page, tc.page)
			}
			runPost(t, ch)
		})
	}
}
