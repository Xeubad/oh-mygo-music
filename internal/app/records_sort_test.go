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

// 之前切换主题或加载下一页会把唱片架重置为第一张，回车打开了别的专辑。
func TestRecordSelectionAfterRefresh(t *testing.T) {
	a := newTestApp()
	a.savedAlbums = []music.Album{
		{ID: "1", Name: "A", Released: "2024"},
		{ID: "2", Name: "B", Released: "2022"},
		{ID: "3", Name: "C", Released: "2023"},
	}
	a.savedAlbumsPaged = paged{loaded: true}
	a.open(route{page: pageSavedAlbums})
	tt := ui.NewTester(a.view, 1240, 760)
	tt.SetDark(true)
	settled(tt)
	clickDownloadUI(t, tt, T("Record shelf"))
	clickDownloadUI(t, tt, T("By year"))
	settled(tt)
	tt.Key(0, ui.KeyRight) // A → C
	settled(tt)
	tt.Resize(880, 580)
	tt.SetDark(false)
	settled(tt)
	a.savedAlbums = append(a.savedAlbums, music.Album{ID: "4", Name: "D", Released: "2025"})
	bump(a.pageRev)
	settled(tt)
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	if a.route.page != pageAlbum || a.route.id != "3" {
		t.Fatalf("refresh moved off C: %+v", a.route)
	}
	a.back()
	settled(tt)
	tt.Key(0, ui.KeyRight) // 按年份 C 的下一张仍是 B
	settled(tt)
	tt.Key(0, ui.KeyEnter)
	settled(tt)
	if a.route.page != pageAlbum || a.route.id != "2" {
		t.Fatalf("lost selection or year order on return: %+v", a.route)
	}
}
