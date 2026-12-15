package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// roamSong 是一首聚合漫游测试要混排的歌。
func roamSong(id, src, name string) music.Track {
	return music.Track{ID: id, Source: src, Name: name, Artists: []music.Artist{{Name: "Band"}}, Duration: 200000}
}

// 混排按固定来源顺序和权重交错：每轮按配额取，配额到了就轮到下一个来源。
func TestRoamMixInterleavesByWeight(t *testing.T) {
	a := newTestApp()
	wave := addFake(a, newFakeSource("wave"))
	a.roam = roamState{
		weights: map[string]int{"fake": 1, "wave": 2},
		buf: map[string][]music.Track{
			"fake": {roamSong("f1", "fake", "F One"), roamSong("f2", "fake", "F Two")},
			"wave": {roamSong("w1", "wave", "W One"), roamSong("w2", "wave", "W Two"),
				roamSong("w3", "wave", "W Three"), roamSong("w4", "wave", "W Four")},
		},
	}
	var names []string
	for _, tr := range a.roamMix([]*library{a.library, wave}) {
		names = append(names, tr.Name)
	}
	want := []string{"F One", "W One", "W Two", "F Two", "W Three", "W Four"}
	if len(names) != len(want) {
		t.Fatalf("mixed %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("mixed %v, want %v", names, want)
		}
	}
}

// 混排按设置的首数取歌：默认 8，可选 16 / 24 / 40。
func TestRoamMixUsesBatchSetting(t *testing.T) {
	a := newTestApp()
	mix := func(batch int) int {
		a.settings.RoamBatch = batch
		buf := make([]music.Track, 60)
		for i := range buf {
			buf[i] = roamSong(fmt.Sprintf("s%d", i), "fake", fmt.Sprintf("S%02d", i))
		}
		a.roam = roamState{weights: map[string]int{"fake": 1}, buf: map[string][]music.Track{"fake": buf}}
		return len(a.roamMix([]*library{a.library}))
	}
	for _, c := range []struct{ set, want int }{{0, 8}, {8, 8}, {16, 16}, {24, 24}, {40, 40}, {17, 8}} {
		if got := mix(c.set); got != c.want {
			t.Errorf("RoamBatch %d mixed %d songs, want %d", c.set, got, c.want)
		}
	}
}

// 刷新漫游只替换待播的漫游推荐：当前歌和手动插队留下，旧推荐换掉。
func TestRefreshRoamReplacesPendingOnly(t *testing.T) {
	a := newTestApp()
	var fresh []music.Track
	for i := range 16 {
		fresh = append(fresh, roamSong(fmt.Sprintf("n%d", i), "fake", fmt.Sprintf("N%02d", i)))
	}
	fake(a).stationNext = func(string) ([]music.Track, error) { return fresh, nil }
	tracks := []music.Track{
		roamSong("a", "fake", "A"), roamSong("b", "fake", "B"),
		roamSong("c", "fake", "C"), roamSong("d", "fake", "D"),
	}
	a.pl.PlayRadio(roamRadioName(), tracks, func(got func([]music.Track)) { got(nil) })
	a.pl.PlayNext(roamSong("manual", "fake", "Manual"))
	a.roam.picks = map[string]string{"fake": "fm"}
	a.roam.weights = map[string]int{"fake": 1}
	a.settings.RoamBatch = 16
	ch := posts(a)
	a.refreshRoam()
	until(t, ch, func() bool { return len(a.pl.Queue()) == 18 })

	if a.pl.Current().ID != "a" {
		t.Fatalf("refreshing interrupted the song playing: %s", a.pl.Current().ID)
	}
	if a.pl.Queue()[1].ID != "manual" {
		t.Fatalf("the hand-queued entry moved or went: %v", a.pl.Queue())
	}
	seen := map[string]bool{}
	for _, tr := range a.pl.Queue() {
		seen[tr.ID] = true
	}
	for _, old := range []string{"b", "c", "d"} {
		if seen[old] {
			t.Errorf("the old recommendation %s was kept", old)
		}
	}
	for i := range 16 {
		if id := fmt.Sprintf("n%d", i); !seen[id] {
			t.Errorf("the refreshed recommendation %s is missing", id)
		}
	}
}

// 一个来源取推荐失败，不挡住其他来源，失败只记在该来源上。
func TestRoamKeepsPlayingWhenOneSourceFails(t *testing.T) {
	a := newTestApp()
	wave := addFake(a, newFakeSource("wave"))
	fake(a).stationNext = func(string) ([]music.Track, error) {
		return []music.Track{song("f1", "F One", "Band")}, nil
	}
	wave.src.(*fakeSource).stationNext = func(string) ([]music.Track, error) {
		return nil, errors.New("the source did not answer")
	}
	a.roam = roamState{
		picks:   map[string]string{"fake": "fm", "wave": "suixin"},
		weights: map[string]int{"fake": 1, "wave": 1},
	}
	ch := posts(a)
	a.startRoam()
	// 两个来源各自回包，等到工作来源起播、失败来源也记下错误为止。
	until(t, ch, func() bool { return a.roamLive() && a.roam.errs["wave"] != "" })

	if len(a.pl.Queue()) != 1 || a.pl.Queue()[0].Name != "F One" {
		t.Fatalf("queue = %v, want only the working source's song", a.pl.Queue())
	}
	if a.roam.errs["wave"] == "" {
		t.Fatal("the failing source has no error to show")
	}
	if a.roam.errs["fake"] != "" {
		t.Fatalf("the working source was marked failed: %q", a.roam.errs["fake"])
	}
}

// 重复的曲目跳过且不占配额：一个来源跳过一首，还会从自己的缓冲里再补一首。
func TestRoamMixSkipsRepeats(t *testing.T) {
	a := newTestApp()
	a.roam = roamState{
		weights: map[string]int{"fake": 1},
		buf: map[string][]music.Track{"fake": {
			roamSong("f1", "fake", "F One"), roamSong("f1", "fake", "F One"),
			roamSong("f2", "fake", "F Two"), roamSong("f3", "fake", "F Three"),
		}},
	}
	first := a.roamMix([]*library{a.library})
	var names []string
	for _, tr := range first {
		names = append(names, tr.Name)
	}
	want := []string{"F One", "F Two", "F Three"}
	if len(names) != len(want) {
		t.Fatalf("mixed %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("mixed %v, want %v", names, want)
		}
	}

	// 已经入队过的歌不会再给一次。
	if again := a.roamMix([]*library{a.library}); len(again) != 0 {
		t.Fatalf("mixed %d songs again, want none", len(again))
	}
}

// 在来源弹层里点站点和频率要真的换上：配置写进设置，页面摘要随即跟着变。
// 回归：只写完配置不重画的话，chip 还是旧的选中样式，看着像点不动。
func TestRoamConfigChipsPickStation(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageRoam, src: "fake"}
	a.library.account = &music.Account{ID: "1", Name: "Me"}
	a.library.stations = []music.Station{{ID: "fm", Name: "Late Night"}, {ID: "heart", Name: "Dawn"}}
	a.roam = roamState{
		picks:   map[string]string{"fake": "fm"},
		weights: map[string]int{"fake": 1},
	}
	ensureSignal(&a.roam.config).Set(true)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)

	if err := tt.Click("Dawn"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.roam.picks["fake"] != "heart" || a.settings.RoamPicks["fake"] != "heart" {
		t.Fatalf("picked %q and saved %q, want heart", a.roam.picks["fake"], a.settings.RoamPicks["fake"])
	}

	if err := tt.Click(roamWeightLabel(2)); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.roam.weights["fake"] != 2 || a.settings.RoamWeights["fake"] != 2 {
		t.Fatalf("weight %d and saved %d, want 2", a.roam.weights["fake"], a.settings.RoamWeights["fake"])
	}
	if texts := strings.Join(tt.Texts(), "\n"); !strings.Contains(texts, "（"+roamWeightLabel(2)+"）") {
		t.Fatalf("the page summary did not follow the pick: %q", texts)
	}
}
