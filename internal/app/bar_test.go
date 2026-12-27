package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// The player bar's buttons swell under the pointer, give as they are pressed,
// and still take the click that follows.
func TestBarButtonsSwellAndGive(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "甲", "乙"), song("2", "丙", "丁")})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	run := func(n int) {
		for i := 0; i < n; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	for _, label := range []string{T("Shuffle"), T("Previous"), T("Play/Pause"), T("Next"), T("Repeat"), T("Queue"), T("More playback options")} {
		idle, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %s button", label)
		}
		tt.MoveTo(ui.Point{X: 5, Y: 5})
		run(20)
		if err := tt.Hover(label); err != nil {
			t.Fatal(err)
		}
		run(12)
		hover, _ := tt.Find(label)
		if hover.W <= idle.W {
			t.Errorf("%s: hovering did not swell it: %v then %v", label, idle, hover)
		}
		tt.PressButton(hover.Center(), 0, 1)
		run(12)
		press, _ := tt.Find(label)
		if press.W >= hover.W {
			t.Errorf("%s: pressing did not give: %v then %v", label, hover, press)
		}
		tt.ReleaseButton(press.Center(), 0)
		run(20)
		if label == T("Shuffle") && !a.pl.Shuffle() {
			t.Errorf("%s: the click after the press did not arrive", label)
		}
	}
}

// On the Now Playing page the play button stays light under the pointer: its
// hover color used to come from the window theme, which turned the white
// button dark gray there.
func TestPlayButtonStaysLightWhenHoveredOnNowPlaying(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "甲", "乙")})
	a.pl.SetLyrics(nil)
	a.nowPlaying.Set(true)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Hover(T("Play/Pause")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	r, ok := tt.Find(T("Play/Pause"))
	if !ok {
		t.Fatal("no play button")
	}
	cr, cg, cb, _ := tt.Image().At(int(r.X+r.W/2), int(r.Y+5)).RGBA()
	if cr>>8 < 200 || cg>>8 < 200 || cb>>8 < 200 {
		t.Errorf("the play button went dark under the pointer: #%02x%02x%02x", cr>>8, cg>>8, cb>>8)
	}
}

// Each playback surface opens the current track's share card through More alone.
func TestPlayerBarSharesFromMore(t *testing.T) {
	for _, tc := range []struct {
		name        string
		width       float32
		playingPage bool
	}{
		{name: "main", width: 1200},
		{name: "compact", width: 700},
		{name: "now playing", width: 1200, playingPage: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.pl.Cue([]music.Track{song("1", "Current track", "Artist")})
			a.pl.SetLyrics(nil)
			a.nowPlaying.Set(tc.playingPage)
			tt := ui.NewTester(a.view, tc.width, 800)
			settled(tt)
			if _, ok := tt.Find(T("Share…")); ok {
				t.Fatal("standalone share button duplicates the playback menu")
			}
			if err := tt.Click(T("More playback options")); err != nil {
				t.Fatal(err)
			}
			if tc.name == "main" {
				if err := tt.Click(T("Track Actions")); err != nil {
					t.Fatal(err)
				}
				if menu := tt.Menu(); len(menu) == 0 || hasMenuItem(menu, T("Share…")) {
					t.Fatalf("track actions should open without a second share action: %v", menu)
				}
				tt.CloseMenu()
			}
			if err := tt.Click(T("Share…")); err != nil {
				t.Fatal(err)
			}
			if a.sharing == nil || a.sharing.track.ID != "1" || !a.sharing.open.Peek() {
				t.Fatal("more options did not open a share card for the current track")
			}
		})
	}
}

// The More popover used to enforce a 212px minimum width and center narrow pill buttons inside it.
func TestPlayerBarMorePopoverCompactAndAligned(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "Current track", "Artist")})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click(T("More playback options")); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	share, ok := tt.Find(T("Share…"))
	if !ok {
		t.Fatal("missing Share action in More popover")
	}
	cover, ok := tt.Find(T("Save Cover"))
	if !ok {
		t.Fatal("missing Save Cover action in More popover")
	}
	actions, ok := tt.Find(T("Track Actions"))
	if !ok {
		t.Fatal("missing Track Actions in More popover")
	}
	if share.X != cover.X || share.X != actions.X || share.W != cover.W || share.W != actions.W {
		t.Fatalf("menu rows not aligned to the same width: share=%v cover=%v actions=%v", share, cover, actions)
	}
	if share.W > 168 {
		t.Fatalf("More popover row too wide: %.1fpx (want <= 168)", share.W)
	}
}

// The blank part of the bar must not activate a track underneath it.
func TestPlayerBarBlankBlocksClick(t *testing.T) {
	a := newTestApp()
	clicks := 0
	tt := ui.NewTester(func() {
		ui.Button("Underlying track").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(playerBarHeight)).OnClick(func() { clicks++ })
		a.playerBar()
	}, 1200, 800)
	tt.ClickAt(ui.Point{X: 4, Y: 780})
	if clicks != 0 {
		t.Fatal("player bar clicked the track beneath it")
	}
}
