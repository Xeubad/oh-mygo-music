package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

func lyricOffsetLabel(value int) string {
	if value < 0 {
		return Tf("Earlier by %d ms", -value)
	}
	if value > 0 {
		return Tf("Later by %d ms", value)
	}
	return T("No offset")
}

func (a *app) lyricTimingControls(c *ui.Context, track *music.Track, global bool) {
	value := a.settings.LyricsOffsetMs
	key := a.lyricTimingKey(track)
	_, overridden := a.settings.SongLyricsOffsets[key]
	if !global {
		value = int(a.lyricOffset(track).Milliseconds())
	}
	ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
		for _, step := range []struct {
			label string
			delta int
		}{{"Earlier 100 ms", -100}, {"Later 100 ms", 100}} {
			disabled := !global && key == "" || step.delta < 0 && value <= -lyricOffsetLimit || step.delta > 0 && value >= lyricOffsetLimit
			if ui.Button(c.Key(step.label), T(step.label)).Height(30).Disabled(disabled).Clicked() {
				a.setLyricOffset(track, value+step.delta, global, false)
			}
		}
		label, disabled := "Restore Default Timing", !overridden
		if global {
			label, disabled = "Reset Timing to Zero", value == 0
		}
		if ui.Button(c.Key("reset"), T(label)).Height(30).Disabled(disabled).Clicked() {
			a.setLyricOffset(track, 0, global, true)
		}
	})
}

func (a *app) lyricTimingButton(c *ui.Context, track *music.Track) {
	button := a.npStageGlassControl(ui.ButtonBase(c.Key("lyric-timing")).Padding(6, 12).FocusRing(false).
		Label(T("Lyric Timing")).Tooltip(T("Lyric Timing")))
	button.Children(func() {
		ui.Text(c, T("Lyric Timing")).FontSize(12).FontWeight(600).TextColor(a.npStageControlText(button))
	})
	open := ui.Local(button, "open", func() bool { return false })
	key := a.lyricTimingKey(track)
	previous := ui.Local(button, "song", func() string { return key })
	if *previous != key {
		*previous, *open = key, false
	}
	if button.Clicked() {
		*open = !*open
	}
	if a.npPane == paneStage && *open {
		a.stageControls.popup = true
	}
	pop := popoverColors(true)
	ui.PopoverBase(c.Key("lyric-timing-popover"), button, open, func(panel ui.Element) {
		panel.AttachTo(button, ui.AnchorBottomEnd, ui.AnchorTopEnd).Margin(8, 0, 0, 0).
			Width(360).Padding(14).Gap(10).Radius(12).Background(pop.fill).Border(.5, pop.edge).TextColor(white)
		ui.Text(c, track.Name).FontSize(13).FontWeight(600).SingleLine()
		_, overridden := a.settings.SongLyricsOffsets[key]
		scope := T("Following default timing")
		if overridden {
			scope = T("Timing for this version")
		}
		ui.Text(c, fmt.Sprintf("%s · %s", scope, lyricOffsetLabel(int(a.lyricOffset(track).Milliseconds())))).FontSize(12).TextColor(white.Alpha(.7))
		lines, _ := a.pl.Lyrics()
		lines = a.displayedLyrics(track, lines)
		if current := lyrics.Index(lines, a.lyricPosition()); current >= 0 {
			ui.Text(c, lines[current].Text).FontSize(15).FontWeight(600).MaxLines(2)
		}
		a.lyricTimingControls(c, track, false)
		if key == "" {
			ui.Text(c, T("A stable song ID is required to remember timing")).FontSize(11).TextColor(white.Alpha(.65))
		}
		ui.Text(c, T("Applies immediately and saves automatically. Audio and MV timing stay unchanged.")).FontSize(11).TextColor(white.Alpha(.65))
		ui.Text(c, T("BetterLyrics receives this timing; keep its extra offset at zero.")).FontSize(11).TextColor(white.Alpha(.65))
		ui.Text(c, T("Exports and shared audio keep the original timestamps.")).FontSize(11).TextColor(white.Alpha(.65))
	})
}
