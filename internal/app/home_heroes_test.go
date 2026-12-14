package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// 切源后的快捷播放只用新平台的可播放历史，切源本身保留原进度和队列。
func TestHomeQuickRecentAfterSwitch(t *testing.T) {
	a := newTestApp()
	without(a, "isLiked")
	_, other := addOther(a)
	tracks := framesTracks(a)
	a.pl.Cue(tracks)
	a.pl.Hold(18 * time.Second)
	other.recent = []music.Track{{ID: "1", Name: "Unavailable", Unavailable: true}, {ID: "2", Name: "Available"}, {ID: "3", Name: "Last"}}
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	chooseSource(t, tt, other.name())
	settled(tt)
	if a.pl.Current().Source != "fake" || len(a.pl.Queue()) != len(tracks) || a.ps.pos.Peek() != 18*time.Second {
		t.Fatalf("switch changed playback: %+v at %v", a.pl.Current(), a.ps.pos.Peek())
	}
	clickShortcut(t, tt, T("Play")+" · "+T("Recently Played"))
	if a.pl.Current().ID != "2" || a.pl.Current().Source != other.id || a.playSource.r != (route{page: pageRecent, src: other.id}) {
		t.Fatalf("wrong shortcut: %+v from %+v", a.pl.Current(), a.playSource)
	}
	if next, ok := a.pl.UpNext(); !ok || next.ID != "3" || next.Source != other.id {
		t.Fatalf("wrong queue: %+v", a.pl.Queue())
	}
}

// 推荐首曲与当前封面重复时，右键插播应使用叠放在最前面的那张。
func TestHomeCoverQueuesVisibleSong(t *testing.T) {
	a := featureApp("")
	without(a, "isLiked", "signIn")
	songs := a.home.Sections[0].Tracks
	for i := range songs {
		songs[i].Album.ImageURL = fmt.Sprintf("cover:%d", i)
	}
	a.pl.Cue([]music.Track{songs[0], songs[2]})
	tt := ui.NewTester(a.view, 880, 580)
	settled(tt)
	queueSongNext(t, tt, Tf("%s cover", songs[1].Name))
	assertUpcomingIDs(t, a, []string{"1", "2", "3"})
}

// 高窗快捷卡和紧凑窗口的电台按钮都从本平台开播，且不离开首页。
func TestHomeQuickStation(t *testing.T) {
	for _, height := range []float32{580, 900} {
		a, ch := radioApp()
		a.route = route{page: pageHome, src: a.id}
		a.mine = []music.Playlist{{ID: "1", Name: "List"}}
		fake(a).stationNext = func(id string) ([]music.Track, error) {
			return sourced(song(id, "First"), song("2", "Second"), song("3", "Last")), nil
		}
		tt := ui.NewTester(a.view, 880, height)
		settled(tt)
		clickShortcut(t, tt, a.stations[0].Name)
		until(t, ch, func() bool { return a.pl.Radio() != "" })
		if a.route.page != pageHome || a.pl.Current().ID != "st" || a.pl.Current().Source != a.id {
			t.Fatalf("wrong station on %v: %+v", a.route, a.pl.Current())
		}
	}
}

// 设置 MM_FRAMES 后核对双主位和两列末行在深浅主题下的可见范围。
func TestHomeHeroesFrames(t *testing.T) {
	dir := framesDir(t)
	lang := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(lang) })
	a := newTestApp()
	without(a, "isLiked")
	a.account = &music.Account{ID: "1", Name: "Alex"}
	fake(a).info.Name = "网易云音乐"
	tracks := framesTracks(a)
	a.recentTracks = tracks
	a.pl.Cue(tracks)
	a.pl.Hold(35 * time.Second)
	a.playSource = &playSource{r: route{page: pageRecent, src: a.id}, title: T("Recently Played")}
	for i, name := range []string{"夜航", "旅行途中", "钢琴曲", "吉他弹唱", "慢慢走", "雨天听歌"} {
		a.mine = append(a.mine, music.Playlist{ID: fmt.Sprint(i), Name: name, ImageURL: tracks[i].Album.ImageURL, Mine: true})
	}
	a.home = &music.Browse{Sections: []music.Section{{Title: "每日推荐", Tracks: tracks[1:5]}, {Title: "推荐歌单", Playlists: []music.Playlist{{ID: "r", Name: "放松一下", ImageURL: "cover:2"}}}}}
	a.stations = []music.Station{{ID: "fm", Name: "私人电台", ImageURL: "cover:1"}, {ID: "drive", Name: "兜风", ImageURL: "cover:2"}, {ID: "quiet", Name: "安静时分", ImageURL: "cover:0"}}
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for _, size := range [][2]float32{{880, 580}, {1040, 690}, {1300, 900}} {
		tt.Resize(size[0], size[1])
		for _, dark := range []bool{true, false} {
			tt.SetDark(dark)
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("home-%.0f-dark-%t.png", size[0], dark), tt.Image())
		}
	}
}
