package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 沿用卡片封面已请求的尺寸，取色不再另载一张大图。
func (a *app) homeTint(url string, px int) {
	if !a.settings.CoverBackdrop || url == "" {
		return
	}
	ui.DynamicOn(func() *artwork { return a.art.watch(sized(url, px), false) }, func(art *artwork) {
		if art == nil || art.failed {
			return
		}
		tint := art.tint
		ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Left(0)).PassThrough(true).Draw(func(q *ui.Painter, r ui.Rect) {
			q.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: .87, Y: .45}, Radius: max(r.H*1.4, r.W*.64), Stops: []ui.GradientStop{{Color: tint.Alpha(.4), At: .2}, {Color: tint.Alpha(0), At: 1}}}, 14)
		})
	})
}

func (a *app) homePlayback(tr *music.Track, h, w float32) {
	p := a.pal
	size := min(h*.64, w*.117)
	ui.Column().Key("resume").Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(h), s.Padding(0, 12), s.Background(p.subtle), s.Radius(14), s.Justify(s.Center), s.Gap((h-108)/6)).Children(func() {
		a.homeTint(tr.Album.ImageURL, 600)
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap((h-108)/12)).Children(func() {
				ui.Row().Style(s.Height(24), s.Gap(5), s.Align(s.Center)).Children(func() {
					ui.Icon(iconWaveform).Style(s.Width(14), s.Height(14), s.TextColor(p.accent))
					ui.Text(func() string {
						if a.ps.playing.Get() {
							return T("Now Playing")
						}
						return T("Continue Listening")
					}).Style(s.FontSize(12.5), s.TextColor(p.muted), s.NoShrink(true))
					ui.DynamicOn(func() *playSource { a.ps.queueRev.Get(); return a.playSource }, func(src *playSource) { a.sourceLink(p.muted, false, false) })
				})
				ui.Text(tr.Name).Label(T("Now Playing")+" · "+tr.Name).Tooltip(tr.Name).Style(s.FontSize(h/9+9), s.FontWeight(700), s.SingleLine(true), s.LineHeight(1.15))
				a.artistLinks(tr, p.muted, p.text, true).Style(s.FontSize(13), s.SingleLine(true))
			})
			ui.ButtonBase().Label(T("Open Now Playing")+" · "+tr.Name).Style(s.Width(size), s.Height(size), s.NoShrink(true)).OnClick(func() { a.nowPlaying.Set(true) }).Children(func() {
				a.cover(tr.Album.ImageURL, 600, size, 9).Style(s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Color: p.cardShade}))
			})
		})
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(a.ps.playing.Get, func(playing bool) {
				icon, text := iconPlay, T("Resume")
				if playing {
					icon, text = iconPause, T("Pause")
				}
				b := pillButton(icon, text, p.text, p.bg).Label(text).Style(s.Height(30), s.Padding(0, 10)).OnClick(a.pl.TogglePlay)
				if w >= 850 {
					b.Children(func() {
						ui.Text(func() string { return clock(a.ps.pos.Get()) }).Style(s.FontSize(12), s.FontFeatures("tnum"))
					})
				}
			})
			open := func(icon *ui.SVG, label string, pane int) {
				iconButton(icon, 16, p.muted, label).Style(s.Width(28), s.Height(28)).OnClick(func() { a.choosePane(pane); a.nowPlaying.Set(true) })
			}
			if tr.ShowID == "" || a.trackLib(tr).can("lyrics") {
				open(iconMic, T("Lyrics"), paneLyrics)
			}
			if tr.ShowID == "" {
				open(iconWaveform, T("Stage"), paneStage)
			}
			a.homeNext()
		})
	})
}
