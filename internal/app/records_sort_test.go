package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 排序后滚轮应从选中的唱片继续翻阅，缺年份的专辑排在已知年份之后。
func TestRecordYearWheel(t *testing.T) {
	a := newTestApp()
	a.savedAlbums = []music.Album{
		{ID: "1", Name: "A", Released: "2001"},
		{ID: "2", Name: "B", Released: "0000-00-00"},
		{ID: "3", Name: "C", Released: "2024-02-01"},
	}
	a.savedAlbumsPaged = paged{loaded: true}
	a.open(route{page: pageSavedAlbums})
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	clickDownloadUI(t, tt, T("Record shelf"))
	clickDownloadUI(t, tt, T("By year"))
	settled(tt)
	cover, ok := tt.Find("A")
	if !ok {
		t.Fatal("missing selected cover")
	}
	tt.Scroll(ui.Point{X: cover.X + cover.W/2, Y: cover.Y + cover.H/2}, 0, 60)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.route.page != pageAlbum || a.route.id != "2" {
		t.Fatalf("unexpected album %+v", a.route)
	}
}
