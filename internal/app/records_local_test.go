package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/local"
	"mygo-music/internal/music"
)

// 本地文件夹的唱片浏览允许拖动换曲，返回歌曲后恢复原歌单。
func TestRecordLocalFolder(t *testing.T) {
	a := newTestApp()
	a.library.id = local.ID
	tracks := framesTracks(a)
	for i := range tracks {
		tracks[i].Source = local.ID
	}
	a.playlists["dir"] = &music.Playlist{ID: "dir", Name: "Folder", Tracks: tracks}
	a.route = route{page: pagePlaylist, src: local.ID, id: "dir"}
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	clickDownloadUI(t, tt, T("Coverflow"))
	settled(tt)
	b, ok := tt.Find(tracks[0].Name)
	if !ok {
		t.Fatal(tt.Texts())
	}
	from := ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	to := ui.Point{X: from.X - 50, Y: from.Y}
	tt.Press(from, 0)
	tt.MoveTo(to)
	tt.Release(to)
	tt.Frame()
	if a.pl.Current() != nil {
		t.Fatal("drag played a song")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.ID != tracks[1].ID || cur.Source != local.ID {
		t.Fatalf("wrong local song %v", cur)
	}
	clickDownloadUI(t, tt, T("Songs"))
	settled(tt)
	if a.localRecords.mode.Peek() != 0 {
		t.Fatal("did not restore list")
	}
}

// 检查收藏专辑网格和唱片架切换后的紧凑布局。
func TestRecordAlbumFrames(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	for _, tr := range framesTracks(a) {
		al := tr.Album
		al.Name, al.ID, al.Released = tr.Name, tr.ID, "2022"
		a.savedAlbums = append(a.savedAlbums, al)
	}
	a.savedAlbumsPaged = paged{loaded: true}
	a.open(route{page: pageSavedAlbums})
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	saveFrame(t, dir, "albums-grid.png", tt.Image())
	clickDownloadUI(t, tt, T("Record shelf"))
	settled(tt)
	saveFrame(t, dir, "albums-shelf.png", tt.Image())
}
