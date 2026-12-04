package app

import (
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// similarData is the songs like one seed track, and how asking for them went.
// They are kept by the seed's ID, so switching songs or sources never shows
// one answer on another song's page.
type similarData struct {
	seed    music.Track
	tracks  []music.Track
	loaded  bool // the source answered, even with nothing
	loading bool
	err     string
}

// openSimilar opens the page of songs like tr, of the source it's from.
func (a *app) openSimilar(lib *library, tr music.Track) {
	if lib == nil || !lib.can("similar") {
		return
	}
	if lib.similar[tr.ID] == nil {
		lib.similar[tr.ID] = &similarData{seed: tr}
	}
	a.openPage(route{page: pageSimilar, src: lib.id, id: tr.ID})
}

func (a *app) loadSimilar(lib *library, id string) {
	d := lib.similar[id]
	// A failed page waits for Retry: loading it again each frame would keep
	// asking a source that is down.
	if d == nil || d.loaded || d.loading || d.err != "" {
		return
	}
	d.loading, d.err = true, ""
	epoch := lib.pageEpoch
	go func() {
		tracks, err := lib.src.Similar(d.seed.ID)
		a.post(func() {
			// 来源换过代或这页已被新的请求替代时，迟到的结果不再落到页面上。
			if !a.libraryCurrent(lib, epoch) || lib.similar[id] != d {
				return
			}
			d.loading = false
			if err != nil {
				d.err = a.problem(lib, err, T("Couldn't load similar songs"), "Similar")
				return
			}
			a.sourceResult(lib, "Similar", nil)
			d.tracks, d.loaded = similarTracks(tracks, d.seed.ID), true
		})
	}()
}

// similarTracks drops the seed and repeats: a source may answer either, and
// either would show the same song twice on its own page.
func similarTracks(tracks []music.Track, seed string) []music.Track {
	out := make([]music.Track, 0, len(tracks))
	seen := map[string]bool{seed: true}
	for _, tr := range tracks {
		if tr.ID == "" || seen[tr.ID] {
			continue
		}
		seen[tr.ID] = true
		out = append(out, tr)
	}
	return out
}

func (a *app) similarPage(c *ui.Context) {
	lib := a.library
	id := a.route.id
	d := lib.similar[id]
	if d == nil {
		a.centered(c, T("Couldn't load similar songs"), nil)
		return
	}
	a.loadSimilar(lib, id)
	if !d.loaded {
		if d.loading {
			s := a.pageShimmer(c)
			a.trackSkeleton(c, s, false, func(c *ui.Context) { a.similarHeaderSkeleton(c, s) })
			return
		}
		a.centered(c, d.err, func() {
			d.err = ""
			a.loadSimilar(lib, id)
		})
		return
	}
	a.trackRows(c, d.tracks, false, func(c *ui.Context) { a.similarHeader(c, d) }, func(c *ui.Context) {
		if len(d.tracks) == 0 {
			a.empty(c, T("No similar songs"))
		}
	})
}

func (a *app) similarHeader(c *ui.Context, d *similarData) {
	p := a.pal
	ui.Row(c).Gap(24).AlignItems(ui.End).Padding(0, 0, 24, 0).Children(func() {
		ui.Box(c).Size(128, 128).Radius(12).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.coverFill(c, d.seed.Album.ImageURL, 400, 12)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			ui.Text(c, T("Similar Songs")).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.Text(c, Tf("Songs like %s", d.seed.Name)).FontSize(13).TextColor(p.muted).MaxLines(2)
			if len(d.tracks) > 0 {
				ui.Row(c).Wrap().Gap(10).Margin(10, 0, 0, 0).Children(func() {
					a.playButtons(c, d.tracks)
				})
			}
		})
	})
}

func (a *app) similarHeaderSkeleton(c *ui.Context, s shimmer) {
	ui.Row(c).Gap(24).AlignItems(ui.End).Padding(0, 0, 24, 0).Children(func() {
		s.bone(c, 12).Size(128, 128)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			s.text(c, 30, 1.2).WidthPercent(40)
			s.text(c, 13, 1.3).WidthPercent(60)
		})
	})
}
