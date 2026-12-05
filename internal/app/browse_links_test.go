package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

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
