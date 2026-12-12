package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

func sourceApp(t *testing.T) (*app, *music.Playlist) {
	t.Helper()
	a := newTestApp()
	lib := a.libOf("fake")
	if lib.playlists == nil {
		lib.playlists = map[string]*music.Playlist{}
	}
	tracks := []music.Track{song("1", "甲"), song("2", "乙"), song("3", "丙")}
	for i := range tracks {
		tracks[i].Album.ImageURL = "https://example.test/cover.png"
	}
	pl := &music.Playlist{ID: "10", Name: "测试歌单", Tracks: tracks}
	lib.playlists[pl.ID] = pl
	a.route = route{page: pagePlaylist, src: "fake", id: pl.ID}
	return a, pl
}

// 从歌单里点歌会记下来源，队列页显示「播放自」，点它回到歌单并定位。
func TestPlaySourceBarReturnsToPlaylist(t *testing.T) {
	a, pl := sourceApp(t)
	a.playTrackFrom(pl.Name, pl.Tracks, 1)
	if src := a.playSource; src == nil || src.title != pl.Name || src.row != 1 || src.r != a.route {
		t.Fatalf("play source %+v, want %q row 1 on the playlist", src, pl.Name)
	}
	a.nowPlaying.Set(true)
	a.npPane.Set(paneQueue)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	label := Tf("Playing from %s", pl.Name)
	if !tt.HasText(label) {
		t.Fatalf("the queue did not show where it plays from: %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.route != (route{page: pagePlaylist, src: "fake", id: pl.ID}) {
		t.Fatalf("went to %+v, want the playlist page", a.route)
	}
	if a.locate != nil {
		t.Fatal("the locate request was not used")
	}
}

// 播放全部也会记下来源，即使队列是从别的页开始播的。
func TestPlayQueueFromRecordsPage(t *testing.T) {
	a, pl := sourceApp(t)
	a.playQueueFrom(pl.Name, pl.Tracks, 0)
	if src := a.playSource; src == nil || src.title != pl.Name || src.r.page != pagePlaylist {
		t.Fatalf("play source %+v", src)
	}
}
