package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// 分栏后左侧播放仍应使用右侧查找的结果，窗口缩放后也不能重新播放整张歌单。
func TestDetailPanelFilteredPlay(t *testing.T) {
	a := editTestApp()
	pl := a.playlists["10"]
	pl.Tracks = framesTracks(a)
	pl.ImageURL, pl.TrackCount = "cover:0", len(pl.Tracks)
	tt := ui.NewTester(a.view, 1240, 760)
	settled(tt)
	if err := tt.Click(T("Search Songs")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Type("slow tide")
	settled(tt)
	tt.Resize(880, 580)
	settled(tt)
	tt.Resize(1440, 900)
	settled(tt)
	if err := tt.Click(Tf("Play %s", i18n.Songs(1))); err != nil {
		t.Fatal(err)
	}
	if q := a.pl.Queue(); len(q) != 1 || q[0].ID != "2" {
		t.Fatalf("played %v, want only Slow Tide", q)
	}
}

// 缺页和未知时长不能给出误导性的合计。
func TestDetailDuration(t *testing.T) {
	tracks := []music.Track{{Duration: 180000}, {Duration: 240000}}
	if got := detailDuration(2, tracks); got == "" || got != formatListenDuration(420000) {
		t.Fatalf("duration = %q", got)
	}
	if detailDuration(3, tracks) != "" {
		t.Fatal("total includes a missing page")
	}
	tracks[1].Duration = 0
	if detailDuration(2, tracks) != "" {
		t.Fatal("total includes a track of unknown duration")
	}
}

// 设置 MM_FRAMES 后目视检查三种作品详情在分栏和窄窗中的操作与文字。
func TestDetailFrames(t *testing.T) {
	dir := framesDir(t)
	language := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(language) })
	for _, page := range []string{"playlist", "album", "artist"} {
		a := newTestApp()
		tracks := framesTracks(a)
		tracks[0].Name += " (Live)"
		ar := tracks[0].Artists[0]
		ar.ImageURL = "cover:2"
		al := tracks[0].Album
		al.ImageURL, al.Artists, al.Released = "cover:1", []music.Artist{ar}, "2024-03-01"
		switch page {
		case "playlist":
			a.playlists["10"] = &music.Playlist{ID: "10", Name: "午夜航线", Owner: "Alex", Description: "沿着海岸慢慢开，听一张适合夜色和长途旅行的歌单。", ImageURL: "cover:0", Tracks: tracks}
			a.route = route{page: pagePlaylist, src: "fake", id: "10"}
		case "album":
			a.albums[al.ID] = &albumData{album: &music.AlbumPage{Album: al, Tracks: tracks}}
			a.route = route{page: pageAlbum, src: "fake", id: al.ID}
		case "artist":
			a.artists[ar.ID] = &artistData{page: &music.ArtistPage{Artist: ar, Tracks: tracks, Albums: []music.Album{al}}}
			a.route = route{page: pageArtist, src: "fake", id: ar.ID}
		}
		tt := ui.NewTester(a.view, 1240, 760)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		for _, size := range [][2]int{{1240, 760}, {1440, 900}, {880, 580}} {
			tt.Resize(float32(size[0]), float32(size[1]))
			tt.SetDark(size[0] == 1440)
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("%s-%d.png", page, size[0]), tt.Image())
		}
	}
}
