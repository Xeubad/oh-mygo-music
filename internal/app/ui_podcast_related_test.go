package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 详情页在目录之后列出「猜你喜欢」；来源没给时整段不出现。
func TestShowPageListsRelatedShows(t *testing.T) {
	a := newTestApp()
	a.shows["5"] = &showData{
		show:     &music.Show{ID: "5", Name: "主书"},
		episodes: []music.Track{{ID: "5-1", Name: "第一期", ShowID: "5", Duration: 600000}},
		related:  []music.Show{{ID: "6", Name: "相关书", Publisher: "同一作者"}},
		page:     paged{loaded: true},
	}
	a.open(route{page: pageShow, id: "5"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("You might also like") {
		t.Fatal("no related section")
	}
	if !tt.HasText("相关书") {
		t.Fatal("related show missing")
	}
}
