package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 待播栏曾吞掉触控板滚动；手动浏览后切歌不能抢回位置，点定位才恢复跟随。
func TestQueueScrollAndLocate(t *testing.T) {
	for _, tc := range []struct {
		name             string
		playing, precise bool
		delta            float32
	}{
		{"playing/trackpad", true, true, 24},
		{"playing/wheel", true, false, 40},
		{"popover/trackpad", false, true, 24},
		{"popover/wheel", false, false, 40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			tracks := make([]music.Track, 60)
			for i := range tracks {
				tracks[i] = song(fmt.Sprint(i), fmt.Sprintf("Track %02d", i))
			}
			a.pl.Cue(tracks)
			a.nowPlaying.Set(tc.playing)
			tt := ui.NewTester(a.view, 1180, 780)
			settled(tt)
			if tc.playing {
				clickPlaying(t, tt, "Up Next")
			} else {
				clickPlaying(t, tt, "Queue")
			}
			anchor := tracks[3].Name
			before := find(t, tt, anchor)
			tt.MoveTo(before.Center())
			tt.Wheel(before.Center(), 0, tc.delta, tc.precise, 0)
			settled(tt)
			after := find(t, tt, anchor)
			if after.Y >= before.Y {
				t.Fatalf("row did not scroll up: %v -> %v", before, after)
			}
			tt.Wheel(before.Center(), 0, -tc.delta, tc.precise, 0)
			settled(tt)
			if row := find(t, tt, anchor); row.Y <= after.Y {
				t.Fatalf("row did not scroll down: %v -> %v", after, row)
			}
			a.pl.JumpQueued(a.pl.QueueEntryID(40))
			settled(tt)
			if _, ok := tt.Find(anchor); !ok {
				t.Fatal("track change stole the manually browsed position")
			}
			tt.Wheel(before.Center(), 0, 720, tc.precise, 0)
			settled(tt)
			far := tracks[16].Name
			browsing := find(t, tt, far)
			a.pl.Next()
			settled(tt)
			if row := find(t, tt, far); row.Y != browsing.Y {
				t.Fatalf("next track moved the queue: %v -> %v", browsing, row)
			}
			clickPlaying(t, tt, "Locate Current Track")
			find(t, tt, "Remove from Queue: "+tracks[41].Name)
			a.pl.JumpQueued(a.pl.QueueEntryID(20))
			settled(tt)
			find(t, tt, "Remove from Queue: "+tracks[20].Name)
		})
	}
}
