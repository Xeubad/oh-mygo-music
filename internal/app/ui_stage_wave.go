package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

var stageWaveStyles = []struct{ id, label string }{
	{"aurora", N("Aurora Wave")},
	{"halo", N("Sonic Halo")},
	{"prism", N("Prism Bars")},
}

func (a *app) stageWaveStyleSetting() string {
	for _, s := range stageWaveStyles {
		if s.id == a.settings.StageWaveStyle {
			return s.id
		}
	}
	return "aurora"
}

// stageWaveFallbackActive reports whether the pure-music native GPU waveform
// visualizer should take over the stage for a track confirmed to have no lyrics.
func (a *app) stageWaveFallbackActive(tr *music.Track) bool {
	if tr == nil || tr.ShowID != "" || a.settings.StageDisableNoLyricsWave {
		return false
	}
	if a.stageLookFor(tr).Style == "mod:blank:blank" {
		return false
	}
	lines, loaded := a.pl.Lyrics()
	return loaded && len(lines) == 0 && !a.pl.LyricsFailed()
}

const stageWaveBars = 48

type stageWaveState struct {
	bars    barState
	peaks   [stageWaveBars]float32
	phase   float64
	lastAt  time.Time
	bassAvg float32
	pulses  [4]float32
}

// sampleSpectrum smoothly interpolates across the 24 FFT bands using cosine
// interpolation for any normalized position t in [0, 1].
func sampleSpectrum(bands [player.Bands]float32, t float32) float32 {
	if t <= 0 {
		return bands[0]
	}
	if t >= 1 {
		return bands[player.Bands-1]
	}
	pos := t * float32(player.Bands-1)
	i := int(pos)
	if i >= player.Bands-1 {
		return bands[player.Bands-1]
	}
	f := pos - float32(i)
	mu := (1 - float32(math.Cos(float64(f)*math.Pi))) * 0.5
	return lerp(bands[i], bands[i+1], mu)
}

func (st *stageWaveState) active() bool {
	for _, v := range st.bars.h {
		if v > 0.004 {
			return true
		}
	}
	for _, v := range st.peaks {
		if v > 0.004 {
			return true
		}
	}
	for _, p := range st.pulses {
		if p > 0 {
			return true
		}
	}
	return false
}

func (st *stageWaveState) step(now time.Time, target [player.Bands]float32, live, playing bool, motion float32) {
	var dt float32
	if !st.lastAt.IsZero() && now.After(st.lastAt) {
		dt = min(float32(now.Sub(st.lastAt).Seconds()), 0.05)
	}
	st.lastAt = now

	st.bars.step(now, target, live && playing)
	bass := st.bars.group(0, 5)
	if playing && motion > 0 {
		st.phase += float64(dt) * (1.4 + float64(bass)*2.2) * float64(motion)
	}

	// Symmetric peak-hold dots for prism bars.
	half := stageWaveBars / 2
	for i := range stageWaveBars {
		dist := float32(math.Abs(float64(i-half)+0.5)) / float32(half)
		val := sampleSpectrum(st.bars.h, dist)
		if val >= st.peaks[i] {
			st.peaks[i] = val
		} else if dt > 0 {
			st.peaks[i] = max(0, st.peaks[i]-0.42*dt)
		}
	}

	// Trigger expanding shockwave rings on sharp bass hits while playing.
	if playing && motion > 0 && bass > st.bassAvg+0.12 && bass > 0.28 {
		for i := range st.pulses {
			if st.pulses[i] == 0 {
				st.pulses[i] = 0.001
				break
			}
		}
	}
	for i := range st.pulses {
		if st.pulses[i] > 0 {
			st.pulses[i] += 0.75 * dt
			if st.pulses[i] >= 1 {
				st.pulses[i] = 0
			}
		}
	}
	if dt > 0 {
		st.bassAvg = lerp(st.bassAvg, bass, min(1, 3.5*dt))
	}
}

func (a *app) waveStage(tr *music.Track, accent style.Color, w, h float32) {
	c := ui.Current()
	waveStyle := a.stageWaveStyleSetting()
	motion := a.stageMotion()
	ink := a.stagePalette.ink
	primary := white
	secondary := white.Alpha(0.65)
	if ink.primary.A != 0 {
		primary = ink.primary
	}
	if ink.secondary.A != 0 {
		secondary = ink.secondary
	}
	if !accent.IsSet() || accent.A == 0 {
		accent = style.RGB(100, 190, 255)
	}
	cool := accent.Mix(style.RGB(90, 190, 255), 0.42)
	warm := accent.Mix(style.RGB(255, 110, 195), 0.36)

	canvas := ui.Box().Key("stage-wave").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0)).PassThrough(true)
	ui.Effect(func() {
		a.ps.playing.Get()
		a.ps.track.Get()
		a.stageTrialRev.Get()
		a.settingsRev.Get()
		canvas.Repaint()
	})
	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		playing := a.pl.Playing()
		levels, live := a.pl.Levels()
		st := &a.stageWave
		st.step(p.Now(), levels, live, playing, motion)

		switch waveStyle {
		case "halo":
			drawWaveHalo(p, r, st, accent, cool, warm, motion)
		case "prism":
			drawWavePrism(p, r, st, accent, cool, warm, motion)
		default:
			drawWaveAurora(p, r, st, accent, cool, warm, motion)
		}

		if (playing || st.active()) && !c.WindowHidden().Peek() {
			wait := 16 * time.Millisecond
			if c.Preferences().ReduceMotion {
				wait = 33 * time.Millisecond
			}
			p.RepaintAfter(wait)
		}
	})

	// Subtle track info anchored cleanly away from the waveform center.
	switch waveStyle {
	case "halo":
		coverSize := min(max(min(w, h)*0.28, 120), 220)
		ui.Column().Key("stage-wave-halo-center").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(18)).PassThrough(true).Children(func() {
			ui.Box().Style(style.Width(coverSize), style.Height(coverSize)).Children(func() {
				a.cover(tr.Album.ImageURL, 480, coverSize, coverSize/2)
			})
			ui.Column().Style(style.Align(style.Center), style.Gap(4), style.Margin(coverSize*0.26, 0, 0, 0)).Children(func() {
				ui.Text(tr.Name).Style(style.FontSize(22), style.FontWeight(700), style.TextColor(primary), style.TextAlign(style.Center), style.MaxWidth(min(520, w*0.76)), style.SingleLine(true))
				if artist := tr.ArtistNames(); artist != "" {
					ui.Text(artist).Style(style.FontSize(13.5), style.TextColor(secondary), style.TextAlign(style.Center), style.MaxWidth(min(480, w*0.7)), style.SingleLine(true))
				}
			})
		})
	case "prism":
		ui.Column().Key("stage-wave-caption").Style(style.Position(style.Absolute), style.Top(max(76, h*0.16)), style.Left(0), style.Right(0), style.Align(style.Center), style.Gap(4)).PassThrough(true).Children(func() {
			ui.Text(tr.Name).Style(style.FontSize(24), style.FontWeight(700), style.TextColor(primary), style.TextAlign(style.Center), style.MaxWidth(min(560, w*0.78)), style.SingleLine(true))
			if artist := tr.ArtistNames(); artist != "" {
				ui.Text(artist).Style(style.FontSize(13.5), style.TextColor(secondary), style.TextAlign(style.Center), style.MaxWidth(min(480, w*0.72)), style.SingleLine(true))
			}
		})
	default:
		ui.Column().Key("stage-wave-caption").Style(style.Position(style.Absolute), style.Bottom(max(44, h*0.11)), style.Left(0), style.Right(0), style.Align(style.Center), style.Gap(4)).PassThrough(true).Children(func() {
			ui.Text(tr.Name).Style(style.FontSize(22), style.FontWeight(700), style.TextColor(primary), style.TextAlign(style.Center), style.MaxWidth(min(560, w*0.78)), style.SingleLine(true))
			if artist := tr.ArtistNames(); artist != "" {
				ui.Text(artist).Style(style.FontSize(13.5), style.TextColor(secondary), style.TextAlign(style.Center), style.MaxWidth(min(480, w*0.72)), style.SingleLine(true))
			}
		})
	}
}

func drawWaveAurora(p *ui.Painter, r ui.Rect, st *stageWaveState, accent, cool, warm style.Color, motion float32) {
	cy := r.Y + r.H*0.50
	ampBase := max(42, min(180, r.H*0.24)) * max(0.35, motion)
	layers := []struct {
		color  style.Color
		from   float32
		to     float32
		speed  float64
		freq   float64
		gain   float32
		offset float32
		stroke float32
	}{
		{cool, 0.0, 0.35, 0.85, 2.2, 1.15, 16, 2.0},
		{accent, 0.15, 0.60, 1.15, 2.9, 1.00, 0, 2.6},
		{warm, 0.35, 0.85, 1.45, 3.6, 0.85, -14, 2.0},
		{white.Mix(cool, 0.35), 0.60, 1.0, 1.80, 4.4, 0.72, 6, 1.5},
	}

	const steps = 64
	for li, layer := range layers {
		var pts [steps + 1]ui.Point
		for i := range steps + 1 {
			u := float32(i) / steps
			win := float32(math.Pow(math.Sin(float64(u)*math.Pi), 1.35))
			bandPos := lerp(layer.from, layer.to, u)
			energy := sampleSpectrum(st.bars.h, bandPos)
			wave := float32(math.Sin(float64(u)*math.Pi*layer.freq*2 + st.phase*layer.speed + float64(li)*1.2))
			wave2 := float32(math.Sin(float64(u)*math.Pi*(layer.freq+1.3)*2 - st.phase*layer.speed*0.7))
			dy := (0.65*wave + 0.35*wave2) * ampBase * layer.gain * (0.12 + 1.15*energy) * win
			pts[i] = ui.Point{X: r.X + u*r.W, Y: cy + layer.offset + dy}
		}

		ribbon := (&ui.Path{}).MoveTo(r.X, cy+layer.offset)
		for i := range steps + 1 {
			ribbon.LineTo(pts[i].X, pts[i].Y)
		}
		ribbon.LineTo(r.X+r.W, cy+layer.offset).Close()
		p.FillPath(ribbon, layer.color.Alpha(0.14))

		crest := (&ui.Path{}).MoveTo(pts[0].X, pts[0].Y)
		for i := 1; i <= steps; i++ {
			midX := (pts[i-1].X + pts[i].X) * 0.5
			midY := (pts[i-1].Y + pts[i].Y) * 0.5
			crest.QuadTo(pts[i-1].X, pts[i-1].Y, midX, midY)
		}
		crest.LineTo(pts[steps].X, pts[steps].Y)
		p.StrokePath(crest, layer.stroke+2.4, layer.color.Alpha(0.22))
		p.StrokePath(crest, layer.stroke, layer.color.Alpha(0.85))
	}

	// Ambient bass-reactive bloom at center.
	bass := st.bars.group(0, 5)
	if bass > 0.05 {
		glow := 90 + 180*bass
		p.Shadow(ui.Rect{X: r.X + r.W*0.5, Y: cy}, 0, 0, 0, glow, glow*0.42, accent.Alpha(0.28*bass))
	}
}

func drawWaveHalo(p *ui.Painter, r ui.Rect, st *stageWaveState, accent, cool, warm style.Color, motion float32) {
	cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
	coverSize := min(max(min(r.W, r.H)*0.28, 120), 220)
	baseR := coverSize*0.5 + 18
	maxRay := max(36, min(140, min(r.W, r.H)*0.19)) * max(0.35, motion)
	bass := st.bars.group(0, 5)

	// Expanding shockwave rings triggered by bass hits.
	for _, age := range st.pulses {
		if age <= 0 {
			continue
		}
		rad := baseR + age*maxRay*1.7
		alpha := (1 - age) * (1 - age) * 0.55
		p.Border(ui.Rect{X: cx - rad, Y: cy - rad, W: rad * 2, H: rad * 2}, accent.Alpha(alpha), 1.5+1.5*(1-age), rad)
	}

	// Soft halo bloom behind the cover.
	p.Shadow(ui.Rect{X: cx - baseR, Y: cy - baseR, W: baseR * 2, H: baseR * 2}, baseR, 0, 0, 28+36*bass, 4+8*bass, accent.Alpha(0.34+0.32*bass))

	const rays = 64
	for i := range rays {
		frac := float32(i) / rays
		// Mirror symmetrically around vertical axis.
		mirror := frac * 2
		if mirror > 1 {
			mirror = 2 - mirror
		}
		energy := sampleSpectrum(st.bars.h, mirror)
		angle := float64(frac)*2*math.Pi - math.Pi/2 + st.phase*0.08
		dx, dy := float32(math.Cos(angle)), float32(math.Sin(angle))
		inner := baseR + 4*bass*motion
		outer := inner + 6 + energy*maxRay
		col := cool.Mix(warm, mirror)
		p.Line(cx+dx*inner, cy+dy*inner, cx+dx*outer, cy+dy*outer, 2.8, col.Alpha(0.35+0.62*clamp01(energy*1.25)))
	}
}

func drawWavePrism(p *ui.Painter, r ui.Rect, st *stageWaveState, accent, cool, warm style.Color, motion float32) {
	cy := r.Y + r.H*0.60
	totalW := min(r.W*0.78, 920)
	startX := r.X + (r.W-totalW)*0.5
	slot := totalW / stageWaveBars
	barW := max(2.5, slot*0.62)
	maxH := max(60, min(220, r.H*0.32)) * max(0.35, motion)
	half := stageWaveBars / 2

	// Subtle glowing horizon line.
	p.Line(startX-16, cy, startX+totalW+16, cy, 1, white.Alpha(0.18))

	for i := range stageWaveBars {
		dist := float32(math.Abs(float64(i-half)+0.5)) / float32(half)
		energy := sampleSpectrum(st.bars.h, dist)
		barH := max(3, energy*maxH)
		x := startX + float32(i)*slot + (slot-barW)*0.5
		colBottom := cool.Mix(accent, dist)
		colTop := warm.Mix(white, 0.25)

		// Main upward bar.
		barRect := ui.Rect{X: x, Y: cy - barH, W: barW, H: barH}
		p.FillGradient(barRect, ui.LinearGradient{Angle: 0, Oklab: true, From: colBottom, To: colTop}, barW*0.45)

		// Mirror reflection downward.
		refH := barH * 0.34
		refRect := ui.Rect{X: x, Y: cy + 3, W: barW, H: refH}
		p.FillGradient(refRect, ui.LinearGradient{Angle: 180, Oklab: true, From: colBottom.Alpha(0.30), To: colBottom.Alpha(0.0)}, barW*0.45)

		// Floating peak-hold luminous dot.
		peakY := cy - max(4, st.peaks[i]*maxH) - 6
		dot := ui.Rect{X: x + (barW-3.5)*0.5, Y: peakY, W: 3.5, H: 3.5}
		p.Fill(dot, white.Mix(colTop, 0.4).Alpha(0.9), 2)
	}
}
