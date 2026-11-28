package plugin

import (
	"testing"
	"time"

	"mygo-music/internal/music"
)

// A plugin's stopped hears how much of a track was heard, in milliseconds.
func TestStoppedTellsThePlugin(t *testing.T) {
	p := load(t, plain, `
export function stopped({ id, heard, duration, finished }) {
  globalThis.ended = { id, heard, duration, finished };
}
export function endedPlay() {
  return globalThis.ended;
}`)
	p.Stopped(music.Track{ID: "t1"}, 30*time.Second, 2*time.Minute, true)
	var got struct {
		ID       string `json:"id"`
		Heard    int64  `json:"heard"`
		Duration int64  `json:"duration"`
		Finished bool   `json:"finished"`
	}
	if err := p.call("endedPlay", nil, &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != "t1" || got.Heard != 30000 || got.Duration != 120000 || !got.Finished {
		t.Errorf("plugin heard %+v", got)
	}
}

// A plugin without stopped is told nothing, and says nothing of it.
func TestStoppedSkipsAPluginWithoutIt(t *testing.T) {
	p := load(t, plain, `export function recent() { return []; }`)
	p.Stopped(music.Track{ID: "t1"}, 30*time.Second, 2*time.Minute, true)
}
