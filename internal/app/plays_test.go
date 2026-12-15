package app

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// 排行的播放次数从 JSON 进入曲目行；零值不显示，普通列表也不保留次数表头。
func TestTrackPlayCounts(t *testing.T) {
	language := i18n.Language()
	t.Cleanup(func() { i18n.SetLanguage(language) })
	for _, language := range []string{i18n.English, i18n.Chinese} {
		t.Run(language, func(t *testing.T) {
			i18n.SetLanguage(language)
			var tracks []music.Track
			if err := json.Unmarshal([]byte(`[
				{"id":"1","name":"曲目甲","duration":180000,"playCount":12},
				{"id":"2","name":"曲目乙","duration":210000,"playCount":7}
			]`), &tracks); err != nil {
				t.Fatal(err)
			}
			a := newTestApp()
			a.playlists["ranking"] = &music.Playlist{ID: "ranking", Name: "听歌排行", Tracks: tracks}
			a.route = route{page: pagePlaylist, src: "fake", id: "ranking"}
			tt := ui.NewTester(a.view, 1200, 800)
			settled(tt)
			for _, label := range []string{T("Plays"), Tf("%d plays", 12), Tf("%d plays", 7)} {
				if _, ok := tt.Find(label); !ok {
					t.Fatalf("ranking is missing %q", label)
				}
			}

			// 首行没有次数时仍须检查其余曲目，不能提前隐藏整个表头。
			tracks[0].PlayCount = 0
			settled(tt)
			if _, ok := tt.Find(T("Plays")); !ok {
				t.Fatal("hid the plays header while another track still has a count")
			}
			if _, ok := tt.Find(Tf("%d plays", 0)); ok {
				t.Fatal("showed a zero play count")
			}

			// 切到缺省字段和显式零值的普通列表，确认旧次数列不会残留。
			var ordinary []music.Track
			if err := json.Unmarshal([]byte(`[
				{"id":"3","name":"普通曲目甲","duration":180000},
				{"id":"4","name":"普通曲目乙","duration":210000,"playCount":0}
			]`), &ordinary); err != nil {
				t.Fatal(err)
			}
			a.playlists["ranking"].Tracks = ordinary
			bump(a.pageRev)
			settled(tt)
			if _, ok := tt.Find(ordinary[0].Name); !ok {
				t.Fatal("the ordinary track list is not visible")
			}
			for _, label := range []string{T("Plays"), Tf("%d plays", 0), Tf("%d plays", 12), Tf("%d plays", 7)} {
				if _, ok := tt.Find(label); ok {
					t.Fatalf("ordinary list kept %q", label)
				}
			}
		})
	}
}
