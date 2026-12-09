package app

import (
	"errors"
	"strings"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

type playbackSwitchDialog struct {
	failure player.PlaybackFeedback
	search  crossSearch
}

func (a *app) playbackSwitchButton(c *ui.Context, tr *music.Track, fb player.PlaybackFeedback, fg, bg ui.Color) {
	if tr == nil || tr != a.pl.Current() || !a.pl.CanSwitchSource(fb) || strings.TrimSpace(tr.Name) == "" {
		return
	}
	btn := ui.ButtonBase(c.Key("switch-source")).Height(24).PaddingX(8).Radius(6).Shrink(0).
		Center().Background(bg).TextColor(fg).Label(T("Switch source"))
	btn.Children(func() { ui.Text(c, T("Switch source")).FontSize(11).FontWeight(600).SingleLine() })
	if !btn.Clicked() {
		return
	}
	a.playbackDetailsOpen = false
	d := &playbackSwitchDialog{failure: fb}
	d.search.query = strings.TrimSpace(tr.Name + " " + tr.ArtistNames())
	d.search.kind = music.SearchTracks
	a.playbackSwitch = d
	for _, lib := range a.libs {
		// 外部播放器可能另行接管队列，此处只提供应用内可验证的音频。
		if lib.id != tr.Source && lib.id != fb.Source && lib.can("search") && lib.can("stream") && lib.src.Info().Playback != music.PlaybackRemote {
			g := &crossGroup{lib: lib, epoch: lib.pageEpoch, page: paged{loading: true}}
			d.search.groups = append(d.search.groups, g)
			go a.loadCrossGroup(&d.search, g, 0, func() bool {
				return a.playbackSwitch == d && a.libraryCurrent(lib, g.epoch) && a.playbackSwitchCurrent(d)
			}, func(err error) string {
				a.sourceResult(lib, "Search", err)
				return T("The search failed")
			})
		}
	}
}

func (a *app) playbackSwitchCurrent(d *playbackSwitchDialog) bool {
	return a.pl.CanSwitchSource(d.failure)
}

func (a *app) playbackSwitchView(c *ui.Context) {
	d := a.playbackSwitch
	open := d != nil && a.playbackSwitchCurrent(d)
	p := a.pal
	ui.DialogBase(c.Key("playback-source-switch"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		w, h := c.Size()
		panel.Width(min(480, w-24)).Height(min(380, h-24)).Padding(16).Gap(10).Radius(12).
			Background(p.bg).Border(1, p.hairline).Label(T("Switch source"))
		panel.Children(func() {
			ui.Text(c, T("Switch source")).FontSize(15).FontWeight(700)
			ui.Text(c, T("The selected version will play from the beginning.")).FontSize(13).TextColor(p.muted)
			ui.Scroll(c.Key("switch-candidates")).Grow(1).MinHeight(0).Gap(6).Children(func() {
				found, searching := false, false
				for _, g := range d.search.groups {
					if !a.libraryCurrent(g.lib, g.epoch) {
						continue
					}
					group := c.Key(g.lib.id)
					ui.Text(group, g.lib.name()).FontSize(12).FontWeight(700)
					switch {
					case g.page.loading:
						searching = true
						ui.Text(group, T("Searching…")).FontSize(12).TextColor(p.muted)
					case g.page.err != "":
						ui.Text(group, g.page.err).FontSize(12).TextColor(p.muted)
					}
					for i, track := range g.res.Tracks {
						if track.ID == "" || track.Source != g.lib.id || track.Unavailable {
							continue
						}
						found = true
						meta := []string{g.lib.name()}
						for _, value := range []string{track.ArtistNames(), track.Album.Name} {
							if value != "" {
								meta = append(meta, value)
							}
						}
						if track.Duration > 0 {
							meta = append(meta, clock(track.Length()))
						}
						label := strings.Join(meta, " · ")
						row := ui.ButtonBase(group.Key(i)).Fill().Column().AlignItems(ui.Start).
							Padding(6, 8).Radius(6).Gap(2).Label(track.Name + " · " + label)
						if row.Hovered() {
							row.Background(p.hover)
						}
						row.Children(func() {
							ui.Text(group, track.Name).FontSize(13).FontWeight(600).SingleLine()
							ui.Text(group, label).FontSize(11).TextColor(p.muted).SingleLine()
						})
						if open && row.Clicked() && a.pl.SwitchSource(d.failure, track, func(err error) {
							if errors.Is(err, player.ErrSourceSwitchRemoteNotStopped) {
								a.toast = T("Couldn't confirm the original source stopped. Pause it and try switching again.")
							} else {
								a.toast = T("Couldn't play the selected source.")
							}
						}) {
							a.toast = T("Switching source…")
							open = false
						}
					}
				}
				if !found && !searching {
					ui.Text(c, T("No playable alternatives found.")).FontSize(13).TextColor(p.muted)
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
		a.playbackSwitch = nil
	}
}
