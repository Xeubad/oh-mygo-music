package app

import (
	"testing"

	"mygo-music/internal/music"
)

// 切到另一章后，已经打开过的书页要重新读第一页，让「上次听到」和续播按钮跟上。
func TestShowPageRefreshesAfterEpisodeSwitch(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	calls := 0
	fake(a).show = func(id string, offset int) (*music.ShowPage, error) {
		calls++
		return &music.ShowPage{
			Show:     music.Show{ID: id, Name: "夜航"},
			Episodes: []music.Track{{ID: "6", Name: "第六期", ShowID: "5", Duration: 600000, Resume: true}},
		}, nil
	}
	a.shows["5"] = &showData{
		show:     &music.Show{ID: "5", Name: "夜航"},
		episodes: []music.Track{{ID: "1", Name: "第一期", ShowID: "5", Duration: 600000}},
		page:     paged{loaded: true},
	}
	a.refreshShowOf(music.Track{ID: "6", Name: "第六期", ShowID: "5", Source: "fake"})
	until(t, ch, func() bool {
		d := a.shows["5"]
		return len(d.episodes) == 1 && d.episodes[0].ID == "6"
	})
	if calls != 1 {
		t.Fatalf("Show asked %d times", calls)
	}
}

// 音源标出的续播章即使位置为 0，也要从那一章开始播。
func TestPlayEpisodesStartsAtResumeChapter(t *testing.T) {
	a := newTestApp()
	a.shows["5"] = &showData{
		show: &music.Show{ID: "5", Name: "夜航"},
		episodes: []music.Track{
			{ID: "1", Name: "第一期", ShowID: "5", Duration: 600000},
			{ID: "2", Name: "第二期", ShowID: "5", Duration: 600000, Resume: true},
		},
		page: paged{loaded: true},
	}
	a.playEpisodes(a.shows["5"])
	cur := a.pl.Current()
	if cur == nil || cur.ID != "2" {
		t.Fatalf("playing %+v", cur)
	}
}
