package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

func recordDownloads(a *app, tracks []music.Track) {
	a.downloads.localFiles = map[string]music.Track{}
	for i := len(tracks) - 1; i >= 0; i-- {
		tr := tracks[i]
		d := &downloadTask{track: tr, path: tr.ID}
		a.attachDownload(d)
		d.card.state = backgroundTaskSucceeded
		a.downloads.localFiles[tr.ID] = tr
	}
	a.downloads.tab = 1
	a.open(route{page: pageDownloads})
}

// 滚轮、键盘和侧面封面翻到的离线歌曲应按原队列播放。
func TestRecordDownloads(t *testing.T) {
	a := newTestApp()
	tracks := framesTracks(a)
	recordDownloads(a, tracks)
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	clickDownloadUI(t, tt, T("Coverflow"))
	settled(tt)
	b, ok := tt.Find(tracks[0].Name)
	if !ok {
		t.Fatal("no cover")
	}
	tt.Scroll(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}, 0, 60)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	clickDownloadUI(t, tt, tracks[3].Name)
	tt.Frame()
	if a.pl.Current() != nil {
		t.Fatal("side cover started playback")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != tracks[3].ID {
		t.Fatalf("unexpected track %v", cur)
	}
}

// 按年份重排后，未知年份排在最后，打开的专辑仍来自当前收藏库。
func TestRecordSavedAlbums(t *testing.T) {
	a := newTestApp()
	a.savedAlbums = []music.Album{{ID: "1", Name: "Album A", Released: "2024-02-01"}, {ID: "2", Name: "Album B"}, {ID: "3", Name: "Album C", Released: "2001"}}
	a.savedAlbumsPaged = paged{loaded: true}
	a.open(route{page: pageSavedAlbums})
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	clickDownloadUI(t, tt, T("Record shelf"))
	settled(tt)
	clickDownloadUI(t, tt, T("By year"))
	settled(tt)
	tt.Key(0, ui.KeyRight)
	settled(tt)
	clickDownloadUI(t, tt, "Album C")
	tt.Frame()
	if a.route.page != pageAlbum || a.route.id != "3" || a.route.src != a.library.id {
		t.Fatalf("unexpected album %+v, can %v, %v", a.route, a.can("album"), tt.Texts())
	}
	a.back()
	settled(tt)
	clickDownloadUI(t, tt, T("Album grid"))
	settled(tt)
	if a.route.page != pageSavedAlbums || a.savedRecords.mode.Peek() != 0 {
		t.Fatal("grid did not return")
	}
}

// 输出两种窗口中含无封面、超长标题的唱片架与立体翻阅。
func TestRecordFrames(t *testing.T) {
	dir := framesDir(t)
	lang := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	defer i18n.SetLanguage(lang)
	for _, sz := range []struct {
		w, h float32
		dark bool
	}{{880, 580, false}, {1280, 840, true}} {
		for _, mode := range []string{"Record shelf", "Coverflow"} {
			a := newTestApp()
			tracks := framesTracks(a)
			tracks[2].Album.ImageURL = ""
			tracks[3].Name = "Paper Boats · 远方的船与夜空中最亮的星星（Live at Tokyo International Forum 2024）"
			tracks[3].Album.Released = "2024-06-01"
			recordDownloads(a, tracks)
			tt := ui.NewTester(a.view, sz.w, sz.h)
			tt.SetDark(sz.dark)
			settled(tt)
			clickDownloadUI(t, tt, T(mode))
			settled(tt)
			for range 3 {
				tt.Key(0, ui.KeyRight)
				tt.Frame()
			}
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("records-%s-%.0f.png", mode, sz.w), tt.Image())
		}
	}
}
