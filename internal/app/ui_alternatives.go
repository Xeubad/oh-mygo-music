package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

type alternativeState struct {
	lib     *library
	epoch   uint64
	seed    music.Track
	current *music.Track
	attempt int
	tracks  []music.Track
	loading bool
	err     string
}

func (a *app) alternativeSource(tr *music.Track) (*library, music.AlternativeFinder) {
	if tr == nil || tr.ID == "" {
		return nil, nil
	}
	lib := a.library
	if tr.Source != "" {
		lib = a.libOf(tr.Source)
	}
	if lib == nil {
		return nil, nil
	}
	finder, _ := lib.src.(music.AlternativeFinder)
	// 插件桥接类型统一有此方法，旧插件仍须按实际导出能力隐藏入口。
	if p := pluginOf(lib); p != nil && !p.Can("alternatives") {
		return nil, nil
	}
	return lib, finder
}

func (a *app) alternativeButton(c *ui.Context, tr *music.Track, fb player.PlaybackFeedback, fg, bg ui.Color) {
	if tr == nil || tr != a.pl.Current() || (!tr.Unavailable && fb.Failure == "") {
		return
	}
	if _, finder := a.alternativeSource(tr); finder == nil {
		return
	}
	label := T("Other versions")
	btn := ui.ButtonBase(c.Key("other-versions")).Height(24).PaddingX(8).Radius(6).Shrink(0).
		Center().Background(bg).TextColor(fg).Label(label)
	btn.Children(func() { ui.Text(c, label).FontSize(11).FontWeight(600).SingleLine() })
	if btn.Clicked() {
		a.openAlternatives(tr)
	}
}

func (a *app) openAlternatives(tr *music.Track) {
	lib, finder := a.alternativeSource(tr)
	if finder == nil {
		return
	}
	d := &alternativeState{
		lib: lib, epoch: lib.pageEpoch, seed: *tr,
		current: a.pl.Current(), attempt: a.pl.Feedback().Attempt,
	}
	d.seed.Source = lib.id // 列表里的曲目可能省略来源，重试仍须查询最初打开的来源。
	a.alternatives = d
	a.playbackDetailsOpen = false
	a.loadAlternatives(d, finder)
}

func (a *app) alternativesCurrent(d *alternativeState) bool {
	// 播放代次也须一致，防止切走又切回同一首歌后接受旧请求或旧点击。
	return a.alternatives == d && a.libraryCurrent(d.lib, d.epoch) &&
		a.pl.Current() == d.current && a.pl.Feedback().Attempt == d.attempt
}

func (a *app) loadAlternatives(d *alternativeState, finder music.AlternativeFinder) {
	if d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		tracks, err := finder.Alternatives(d.seed.ID)
		a.post(func() {
			if !a.alternativesCurrent(d) {
				return
			}
			d.loading = false
			if err != nil {
				a.sourceResult(d.lib, "Alternatives", err)
				d.err = T("Couldn't load other versions")
				return
			}
			a.sourceResult(d.lib, "Alternatives", nil)
			d.tracks = nil
			for _, track := range tracks {
				if track.ID == "" || track.Unavailable {
					continue
				}
				if track.Source == "" {
					track.Source = d.lib.id
				} else if a.libOf(track.Source) == nil {
					continue
				}
				d.tracks = append(d.tracks, track)
			}
		})
	}()
}

func (a *app) alternativesView(c *ui.Context) {
	d := a.alternatives
	open := d != nil && a.alternativesCurrent(d)
	p := a.pal
	ui.DialogBase(c.Key("other-versions-dialog"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		w, h := c.Size()
		panel.Width(min(480, w-24)).Height(min(380, h-24)).Padding(16).Gap(10).Radius(12).
			Background(p.bg).Border(1, p.hairline).Label(T("Other versions"))
		panel.Children(func() {
			ui.Text(c, T("Other versions")).FontSize(15).FontWeight(700)
			ui.Text(c, d.seed.Name).FontSize(13).TextColor(p.muted).SingleLine()
			ui.Text(c, T("Choosing a version replaces Up Next and starts from the beginning.")).FontSize(12).TextColor(p.muted)
			ui.Scroll(c.Key("alternative-tracks")).Grow(1).MinHeight(0).Gap(6).Children(func() {
				switch {
				case d.loading:
					ui.Text(c, T("Loading…")).FontSize(13).TextColor(p.muted)
				case d.err != "":
					ui.Text(c, d.err).FontSize(13).TextColor(p.muted)
					if ui.Button(c.Key("retry-alternatives"), T("Retry")).Clicked() {
						_, finder := a.alternativeSource(&d.seed)
						if finder != nil && a.alternativesCurrent(d) {
							a.loadAlternatives(d, finder)
						}
					}
				case len(d.tracks) == 0:
					ui.Text(c, T("No playable alternatives found.")).FontSize(13).TextColor(p.muted)
				}
				for i, track := range d.tracks {
					row := ui.ButtonBase(c.Key(i)).Fill().Column().AlignItems(ui.Start).
						Padding(8).Radius(6).Gap(3).Label(track.Name)
					if row.Hovered() {
						row.Background(p.hover)
					}
					row.Children(func() {
						ui.Text(c, track.Name).FontSize(13).FontWeight(600).SingleLine()
						var meta []string
						for _, text := range []string{track.ArtistNames(), track.Album.Name} {
							if text != "" {
								meta = append(meta, text)
							}
						}
						if track.Duration > 0 {
							meta = append(meta, clock(track.Length()))
						}
						if len(meta) != 0 {
							ui.Text(c, strings.Join(meta, " · ")).FontSize(11).TextColor(p.muted).SingleLine()
						}
					})
					if row.Clicked() && a.alternativesCurrent(d) {
						// shortcut: 其他版本直接替换队列，需要保留原队列时再升级为插入或单项替换。
						a.pl.PlayTrack(d.tracks, i)
						open = false
					}
				}
			})
			ui.Row(c).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("close"), T("Close")).Clicked() {
					open = false
				}
			})
		})
	})
	if !open {
		a.alternatives = nil
	}
}
