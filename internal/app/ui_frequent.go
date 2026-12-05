package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
	"mygo-music/internal/music"
)

// loadFrequent asks the source for the songs it says are played most lately.
// Only a source that keeps play counts answers; without one the page is empty.
func (a *app) loadFrequent(lib *library) {
	if lib == nil || lib.frequentPaged.loading {
		return
	}
	f, ok := lib.src.(music.Frequent)
	if !ok {
		lib.frequentPaged.loaded = true
		return
	}
	lib.frequentPaged.loading, lib.frequentPaged.err = true, ""
	epoch := lib.pageEpoch
	go func() {
		tracks, err := f.Frequent()
		a.post(func() {
			if !a.libraryCurrent(lib, epoch) {
				return
			}
			lib.frequentPaged.loading = false
			if err != nil {
				lib.frequentPaged.err = a.problem(lib, err, T("Couldn't load what you play often"), "Frequent")
				return
			}
			a.sourceResult(lib, "Frequent", nil)
			lib.frequent, lib.frequentAt = tracks, time.Now()
			lib.frequentPaged.loaded = true
		})
	}()
}

// frequentPage lists what the listener plays most lately, most played first.
// It's the same list as any other: a click plays it from there, and the header
// plays or shuffles all of it, which browsing alone never changes.
func (a *app) frequentPage(c *ui.Context) {
	lib := a.library
	tracks := lib.frequent
	p := a.pal
	header := func(c *ui.Context) {
		ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
			ui.Box(c).Size(212, 212).Radius(14).Center().Shadow(0, 18, 40, -10, p.cardShade).TextColor(white).
				LinearGradient(ui.LinearGradient{Angle: 135, Oklab: true, From: ui.Oklch(0.72, 0.14, 210), To: ui.Oklch(0.52, 0.19, 260)}).
				Children(func() { ui.Icon(c, iconRepeat).Size(84, 84) })
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
				ui.Text(c, T("Smart Playlist")).FontSize(12).FontWeight(600).TextColor(p.accent)
				ui.Text(c, a.builtinTitle("frequent")).FontSize(30).FontWeight(800).LetterSpacing(-0.6)
				if lib.frequentPaged.loaded {
					ui.Text(c, i18n.Songs(len(tracks))).FontSize(13).TextColor(p.muted)
				}
				if len(tracks) > 0 {
					ui.Row(c).Wrap().Gap(10).Margin(10, 0, 0, 0).Children(func() { a.playButtons(c, tracks) })
				}
			})
		})
	}
	if !lib.frequentPaged.loaded {
		if lib.frequentPaged.err != "" {
			a.centered(c, lib.frequentPaged.err, func() { a.loadFrequent(lib) })
			return
		}
		a.trackSkeleton(c, a.pageShimmer(c), true, header)
		return
	}
	footer := func(c *ui.Context) {
		if len(tracks) == 0 {
			// 旧书库没有播放次数，常听从升级后的播放开始积累。
			a.empty(c, T("Songs you play often will show here"))
		}
	}
	a.trackRows(c, tracks, true, header, footer)
}
