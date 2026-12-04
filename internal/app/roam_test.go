package app

import (
	"errors"
	"testing"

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
