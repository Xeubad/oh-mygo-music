package app

import (
	"testing"
	"time"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// A source hears how a play ended, unless the listener turned reporting off.
func TestPlayReportRespectsSettings(t *testing.T) {
	a := newTestApp()
	got := make(chan player.PlayEnd, 1)
	fake(a).stopped = func(track music.Track, heard, duration time.Duration, finished bool) {
		got <- player.PlayEnd{Track: track, Heard: heard, Duration: duration, Finished: finished}
	}
	a.setupPlayReport()
	report := func() {
		a.pl.Reported(player.PlayEnd{
			Track: music.Track{ID: "1", Source: "fake"}, Heard: 3 * time.Second, Duration: time.Minute,
		})
	}
	report()
	select {
	case end := <-got:
		if end.Track.ID != "1" || end.Heard != 3*time.Second {
			t.Fatalf("the source heard %+v", end)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the source wasn't told how the play ended")
	}
}

// Turning reporting off for one source leaves the others on.
func TestPlayReportOffBySource(t *testing.T) {
	a := newTestApp()
	a.settings.PlayReportOffSources = []string{"other"}
	a.setupPlayReport()
	if a.pl.Record == nil {
		t.Fatal("the player isn't told which sources to report")
	}
	if a.pl.Record("other") {
		t.Error("a source turned off is still reported")
	}
	if !a.pl.Record("fake") {
		t.Error("a source left on isn't reported")
	}
	a.settings.PlayReportOff = true
	if a.pl.Record("fake") {
		t.Error("reported with reporting off")
	}
}
