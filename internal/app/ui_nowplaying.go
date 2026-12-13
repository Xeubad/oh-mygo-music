package app

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

var white = mygostyle.RGB(255, 255, 255)

// npSpring is how Now Playing comes and goes, sliding or growing out of the
// player bar's cover and shrinking back into it, and how it springs back
// from a pull too short to close it.
var npSpring = ui.SpringOptions{Duration: 340 * time.Millisecond}

// npFade is how Now Playing comes and goes while the desktop asks for less
// motion: it fades, in place.
var npFade = ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}

func (a *app) syncNPWindowButtons(open bool) {
	buttons := mygo.ThemeSystem
	if open {
		buttons = mygo.ThemeDark
		if a.stageChromeLight() {
			buttons = mygo.ThemeLight
		}
	}
	if a.win != nil && a.npWindowTheme != buttons {
		a.npWindowTheme = buttons
		a.win.SetWindowButtonsTheme(buttons)
	}
}

// npAtRest reports whether Now Playing showed at rest: all open, with
// nothing pulling on it, or all gone.
func (a *app) npAtRest(open bool) bool {
	if open {
		return a.npT.Get() >= 1 && a.npShift.Get() == 0 && !a.npHeld.Get()
	}
	return a.npT.Get() <= 0
}

type pullSample struct {
	at time.Time
	y  float32
}

// nowPlayingLayer holds Now Playing over the whole window. It slides up
// from below the window as it opens, as it is, and back down out of it as
// it closes; with less motion, it only fades. Growing out of the cover, an
// experiment the listener turns on, it grows out of the cover in the
// player bar as it opens, a card that takes the window, the cover flying
// out of the bar to its place, and shrinks back into it as it closes.
// Pulled down, it follows the pointer, growing out of the cover smaller and
// rounder the farther it goes, and let go far or fast enough it falls the
// rest of the way; otherwise it springs back. The layer stays on top all
// the way, rather than leaving as an exit transition would, under the rest
// of the window: that would show it going over the sidebar's material
// while the page above it hid it at once.
func (a *app) nowPlayingLayer(npOpen *ui.Memo[bool]) {
	c := ui.Current()
	size := c.Size()

	initT := float32(0)
	if npOpen.Peek() {
		initT = 1
	}
	openAnim := ui.NewAnimated(initT, ui.Animation{Spring: npSpring})
	pullAnim := ui.NewAnimated(0, ui.Animation{Spring: npSpring})

	// Mirror animated values into app signals for npMorph/npRise/bar cover.
	ui.Watch(openAnim.Get, func(v, _ float32) { a.npT.Set(v) })
	ui.Watch(pullAnim.Get, func(v, _ float32) { a.npShift.Set(v) })

	stillMemo := ui.NewMemo(func() bool {
		a.settingsRev.Get()
		return c.Preferences().ReduceMotion || !a.settings.GrowFromCover
	})
	ui.Watch(stillMemo.Get, func(v, _ bool) { a.npStill.Set(v) })

	var customClose bool
	ui.Watch(npOpen.Get, func(open, prev bool) {
		a.syncNPWindowButtons(open)
		if open == prev {
			return
		}
		if !open && customClose {
			customClose = false
			return
		}
		target := float32(0)
		if open {
			target = 1
		}
		if c.Preferences().ReduceMotion {
			openAnim.Animate(target, npFade)
		} else {
			openAnim.Animate(target, ui.Animation{Spring: npSpring})
		}
		if !open {
			a.npHeld.Set(false)
			a.npPull = 0
			pullAnim.Animate(0, ui.Animation{Spring: npSpring})
		}
	})

	visible := ui.NewMemo(func() bool {
		if a.ps.track.Get() == nil && a.wallBrowse == nil {
			return false
		}
		return npOpen.Get() || openAnim.Get() > 0 || !openAnim.Settled()
	})
	ui.Watch(visible.Get, func(vis, _ bool) {
		if !vis {
			a.queueAt = -1
			if a.mv.player != nil || a.mv.proxy != nil || a.mv.key != "" {
				a.closeMV()
			}
			if !a.nowPlaying.Peek() {
				a.wallBrowse = nil
			}
		}
	})

	// Pull-down gesture state on the layer.
	var (
		pressing bool
		startY   float32
		samples  [8]pullSample
		nsamp    int
	)
	record := func(now time.Time, y float32) {
		if nsamp < len(samples) {
			samples[nsamp] = pullSample{now, y}
			nsamp++
			return
		}
		copy(samples[:], samples[1:])
		samples[len(samples)-1] = pullSample{now, y}
	}
	velocity := func(now time.Time) float32 {
		if nsamp < 2 {
			return 0
		}
		last := samples[nsamp-1]
		if now.Sub(last.at) > 100*time.Millisecond {
			return 0
		}
		first := samples[0]
		for i := nsamp - 2; i >= 0; i-- {
			first = samples[i]
			if last.at.Sub(first.at) >= 60*time.Millisecond {
				break
			}
		}
		dt := last.at.Sub(first.at).Seconds()
		if dt <= 0.001 {
			return 0
		}
		return (last.y - first.y) / float32(dt)
	}

	layer := ui.Box().Key("now-playing-layer").Style(
		mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0),
		mygostyle.Invisible(func() bool { return !visible.Get() }),
		mygostyle.ClipInset(func() mygostyle.Inset {
			if stillMemo.Get() {
				return mygostyle.Inset{}
			}
			t, shift := openAnim.Get(), pullAnim.Get()
			k := 1 - clamp01(t)
			if k == 0 && shift == 0 {
				return mygostyle.Inset{}
			}
			sz := size.Get()
			w, h := sz.Width, sz.Height
			from := a.npFromRect(w, h)
			radius := npFromRadius*k + 28*clamp01(shift/120)
			return mygostyle.Inset{
				Top:    from.Y * k,
				Right:  (w - from.X - from.W) * k,
				Bottom: (h - from.Y - from.H) * k,
				Left:   from.X * k,
				Radius: radius,
			}
		}),
		ui.LiveOpacity(func() float32 {
			if c.Preferences().ReduceMotion {
				if t := openAnim.Get(); t < 1 {
					return max(t, 0)
				}
			}
			return 1
		}),
		ui.LivePose(func() mygostyle.Transform {
			t, shift := openAnim.Get(), pullAnim.Get()
			reduce := c.Preferences().ReduceMotion
			still := stillMemo.Get()
			h := max(1, size.Get().Height)
			if still && !reduce {
				// Slide up/down and follow pull down.
				if k := 1 - clamp01(t); k > 0 || shift != 0 {
					return mygostyle.Transform{Y: h*k + shift}
				}
				return mygostyle.Transform{}
			}
			if !still && shift != 0 {
				pulled := clamp01(shift / h)
				sc := 1 - 0.12*pulled
				return mygostyle.Transform{
					OriginX: mygostyle.Frac(0.5),
					OriginY: mygostyle.Frac(0),
					Scale:   sc,
					Y:       shift,
				}
			}
			return mygostyle.Transform{}
		}),
	).PassThrough(func() bool {
		return !npOpen.Get()
	})

	layer.OnPointer(func(ev ui.PointerEvent) {
		h := max(1, size.Get().Height)
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 || !npOpen.Peek() || a.npPane.Peek() == paneWall || a.npPane.Peek() == paneMV {
				return
			}
			pressing = true
			startY = ev.Window.Y
			nsamp = 0
			record(c.Now(), ev.Window.Y)
		case ui.PointerMove:
			if !pressing || !npOpen.Peek() {
				return
			}
			dy := ev.Window.Y - startY
			if !a.npHeld.Peek() && math.Abs(float64(dy)) < 3 {
				return
			}
			a.npHeld.Set(true)
			a.npPull = dy
			record(c.Now(), ev.Window.Y)
			// Pulled up, it gives less and less.
			pullAnim.Jump(ui.Rubberband(dy, 0, h, h))
		case ui.PointerRelease, ui.PointerCancel:
			if !pressing {
				return
			}
			pressing = false
			held := a.npHeld.Peek()
			pull := a.npPull
			a.npHeld.Set(false)
			a.npPull = 0
			if ev.Kind != ui.PointerCancel && held && npOpen.Peek() {
				vy := velocity(c.Now())
				if pull > h*0.2 || (pull > 24 && vy > 700) {
					// Let go far enough, or thrown: it falls the rest of the way
					// as fast as it was thrown.
					sp := npSpring
					sp.Velocity = -max(vy, 0) / h
					customClose = true
					a.nowPlaying.Set(false)
					if c.Preferences().ReduceMotion {
						openAnim.Animate(0, npFade)
					} else {
						openAnim.Animate(0, ui.Animation{Spring: sp})
					}
				}
			}
			pullAnim.Animate(0, ui.Animation{Spring: npSpring})
		}
	})

	layer.Children(func() {
		ui.Show(visible.Get, func() {
			// 切歌、切换页签或修改设置后校正一次，避免在绘制期间回写状态。
			type paneState struct{ selected, available int }
			ui.Watch(func() paneState {
				a.settingsRev.Get()
				pane := a.npPane.Get()
				return paneState{pane, a.availablePane(a.ps.track.Get(), pane)}
			}, func(p, _ paneState) {
				if p.selected != p.available {
					a.npPane.Set(p.available)
				}
			})
			// 解码器的开关属于页签生命周期，绘制和尺寸变化不应重新发起加载。
			type movie struct {
				track *music.Track
				rev   int
			}
			ui.Watch(func() movie {
				a.settingsRev.Get()
				tr := a.ps.track.Get()
				if a.mvShown() {
					return movie{tr, a.mvRev.Get()}
				}
				return movie{}
			}, func(m, _ movie) {
				if m.track != nil {
					a.openMV()
				} else if a.mv.player != nil || a.mv.proxy != nil || a.mv.key != "" {
					a.closeMV()
				}
			})
			ui.Dynamic(func() {
				tr := a.ps.track.Get()
				a.ps.stream.Get()
				a.settingsRev.Get()
				a.previewRev.Get()
				pane := a.npPane.Get()
				if pane == paneStage {
					a.webStageRev.Get()
					c.WindowHidden().Get()
					a.nowPlaying.Get()
				}
				video := false
				if pane == paneMV && a.mvShown() {
					a.mvRev.Get()
					if tr != nil && a.mv.key == bindingKeyOf(tr) {
						video = a.mv.frame != nil || a.mv.player != nil && a.mv.player.Ready()
					}
				}
				a.nowPlayingView(pane, video)
				// 页签或网页底色变化时播放页仍然打开，仅监听开关会漏掉按钮配色。
				a.syncNPWindowButtons(npOpen.Peek())
			})
		})
	})
}

// npFromRect is the player bar's cover, in a window w by h, that Now
// Playing grows out of: where the bar last showed it, or where the bar
// would, before it has.
func (a *app) npFromRect(w, h float32) ui.Rect {
	if a.npFrom.W > 0 {
		return a.npFrom
	}
	// 尚未点过小封面时也要落在底栏中线。
	return ui.Rect{X: sidebarWidth + 24, Y: h - (playerBarHeight+48)/2, W: 48, H: 48}
}

// npMorph moves e, a cover of Now Playing, out of the player bar's cover
// to its place as Now Playing opens, and back into it as it closes: the
// song in the bar grows into the view.
func (a *app) npMorph(e ui.Element) ui.Element {
	c := ui.Current()
	size := c.Size()
	return e.Style(ui.LivePose(func() mygostyle.Transform {
		t := a.npT.Get()
		if t >= 1 || a.npStill.Get() {
			return mygostyle.Transform{}
		}
		b := e.LayoutBounds()
		if b.W <= 0 {
			return mygostyle.Transform{}
		}
		sz := size.Get()
		from := a.npFromRect(sz.Width, sz.Height)
		k := 1 - t
		s := 1 + (from.W/b.W-1)*k
		return mygostyle.Transform{
			OriginX: mygostyle.Frac(0),
			OriginY: mygostyle.Frac(0),
			X:       (from.X - b.X) * k,
			Y:       (from.Y - b.Y) * k,
			Scale:   s,
		}
	}))
}

// npRadius is the corner radius, r at rest, of a cover size across that
// npMorph moves: its corners, shrinking with it, stay as round on screen
// as they are on its way to the bar's cover's, and are that round as it
// gets there, rather than going sharp and rounding at once as the bar's
// cover takes its place.
func (a *app) npRadius(r, size float32) float32 {
	c := ui.Current()
	t := a.npT.Get()
	if t >= 1 || a.npStill.Get() {
		return r
	}
	sz := c.Size().Get()
	k := 1 - clamp01(t)
	s := 1 + (a.npFromRect(sz.Width, sz.Height).W/max(1, size)-1)*k // as npMorph scales it
	return min(lerp(r, npFromRadius, k)/max(0.01, s), size/2)
}

// npFromRadius is the corner radius of the player bar's cover.
const npFromRadius = 8

// npRise fades e in and lifts it into place as Now Playing opens, once the
// cover is on its way: the nth of the things that do, one after another,
// going again the other way as it closes.
func (a *app) npRise(e ui.Element, n int) ui.Element {
	from := 0.3 + 0.07*float32(n)
	return e.Style(
		ui.LiveOpacity(func() float32 {
			t := a.npT.Get()
			if t >= 1 || a.npStill.Get() {
				return 1
			}
			return smoothstep(from, from+0.4, t)
		}),
		ui.LivePose(func() mygostyle.Transform {
			t := a.npT.Get()
			if t >= 1 || a.npStill.Get() {
				return mygostyle.Transform{}
			}
			k := smoothstep(from, from+0.4, t)
			return mygostyle.Transform{Y: 24 * (1 - k)}
		}),
	)
}

func (a *app) nowPlayingView(pane int, video bool) {
	c := ui.Current()
	a.backdropCache.covered = ui.Rect{} // 只相信本次构建的舞台；切页、无歌词或尺寸变动时完整绘制。
	pl := a.pl
	tr := pl.Current()
	sz := c.Size().Get()
	w, h := sz.Width, sz.Height
	if tr == nil && a.wallBrowse == nil {
		return
	}
	if tr == nil {
		// 还没在播放：浏览墙自己铺满，不画封面、页签和播控。
		root := ui.Box().Key("now-playing").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Background(mygostyle.Hex("#0b0b0d")), mygostyle.TextColor(white))
		pointerIn := ui.NewSignal(false)
		root.OnHover(pointerIn.Set)
		root.Children(func() { a.wallPane(nil, nil, white, w, h, pointerIn) })
		return
	}
	art := a.art.watch(sized(tr.Album.ImageURL, 600), true)
	// The colors stay the last song's while its cover loads, rather than
	// going gray between the two.
	shown := art
	if art == nil && tr.Album.ImageURL != "" {
		shown = a.npArt
	}
	if pane == paneStage && (art == nil || art.failed) {
		// 封面刚切换时不要用上一首的强调色冒充本曲的本地配色。
		shown = nil
	}
	a.npArt = shown
	tint := mygostyle.RGB(120, 120, 130)
	if shown != nil && !shown.failed {
		tint = shown.tint
	}
	accent := tint.Mix(white, 0.45)
	if pane == paneStage {
		a.stagePalette.ink = a.resolveStageInk(tr, accent)
		// 先更新色板，暂停时换歌或切配色也能在同一帧换底色和原生控件。
		if a.webStageVisible() && a.stageWeb.view != nil && !c.WindowHidden().Get() {
			// 时钟要按播放状态定期推给网页，用定时信号驱动，不再靠整帧重建。
			webTick := ui.NewSignal(0)
			ui.Dynamic(func() {
				webTick.Get()
				ensureSignal(&a.controlsVisible).Get()
				a.ps.lyricsRev.Get()
				a.ps.seekRev.Get()
				a.ps.playing.Get()
				if !a.webStageVisible() || a.stageWeb.view == nil || ui.Current().WindowHidden().Get() {
					return
				}
				scheduleIn(webTick, a.updateWebStage(tr, art))
			})
		}
		if a.webStageVisible() && a.stageWeb.ink.bg.A != 0 {
			a.stagePalette.ink = a.stageWeb.ink
		}
		accent = a.stagePalette.ink.accent
	}

	// Near the bar, the card is only its cover, the rest gone clear.
	bg := mygostyle.Hex("#0b0b0d")
	readingStage := pane == paneStage && (a.stageStyleFor(tr) == "fume" || a.stageStyleFor(tr) == "cadenza") && !a.settings.Fog
	if readingStage {
		bg = tint.Mix(bg, 0.84)
	}
	if pane == paneStage && a.stagePalette.ink.bg.A != 0 {
		bg = a.stagePalette.ink.bg
	}
	background := func() mygostyle.Color {
		if t := a.npT.Get(); t < 1 && !a.npStill.Get() {
			return bg.Alpha(smoothstep(0, 0.35, t))
		}
		return bg
	}
	root := ui.Box().Key("now-playing").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Background(background), mygostyle.TextColor(white))
	// The pointer is over the view whenever it is in the window.
	pointerIn := ui.NewSignal(false)
	root.OnHover(pointerIn.Set)
	root.Children(func() {
		// 在线 MV 背景：歌有绑定且当前视图该显示时，静音视频铺在最底层。
		// 无绑定或关闭时保持原封面背景，不占解码器。
		if a.mvShown() {
			a.mvLayer(tr, w, h)
		}
		// Its colors bloom out of the bar's cover as it opens.
		bloom := ui.Box().Key("bloom").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0)).PassThrough(true)
		bloom.Style(ui.LiveOpacity(func() float32 {
			if a.npStill.Get() {
				return 1
			}
			return smoothstep(0.05, 0.55, a.npT.Get())
		}),
			ui.LivePose(func() mygostyle.Transform {
				t := a.npT.Get()
				if t >= 1 || a.npStill.Get() {
					return mygostyle.Transform{}
				}
				from := a.npFromRect(w, h)
				return mygostyle.Transform{OriginX: mygostyle.Frac((from.X + from.W/2) / max(1, w)), OriginY: mygostyle.Frac((from.Y + from.H/2) / max(1, h)), Scale: 1 + 0.3*(1-clamp01(t))}
			}))
		bloom.Children(func() {
			if a.webStageVisible() {
				return
			}
			if pane == paneStage && a.stagePalette.ink.bg.A != 0 {
				// 无视频时根节点已经铺好实底，省去一遍全屏混合。
				if video {
					ui.Box().Key("song-stage-color").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Background(bg.Alpha(0.90))).PassThrough(true)
					return
				}
			}
			if readingStage {
				if shown != nil && a.settings.CoverBackdrop {
					// 用缓存的小图直接采样；调低模糊时渐显清晰封面。暗度合并进贴图，省去整屏柔焦和蒙层。
					style := a.settings.CoverBackdropStyle
					level := uint8(255 * (0.50 - 0.24*clamp01(float32(style.Shade/100))))
					shade := mygostyle.RGB(level, level, level)
					soft := clamp01(float32(style.Blur / 50))
					ui.Box().Key("stage-cover-wash").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Overflow(mygostyle.Clip)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
						if (soft < 1 || shown.backdrop == nil) && shown.bmp != nil {
							bw, bh := shown.bmp.Size()
							if bw > 0 && bh > 0 {
								p.ImageRegion(shown.bmp, ui.Rect{}, coverRect(r, float32(bw), float32(bh)), ui.ImageOptions{Tint: shade})
							}
						}
						if soft > 0 && shown.backdrop != nil {
							p.ImageRegion(shown.backdrop, ui.Rect{}, coverRect(r, 48, 48), ui.ImageOptions{Tint: shade.Alpha(soft)})
						}
					})
				}
				return
			}
			// 减少透明度时，模糊材质会填充系统主题底色，盖掉沉浸页的深色封面背景。
			useMaterial := !c.Preferences().ReduceTransparency && pane != paneWall
			if pane == paneStage && a.settings.CoverBackdrop {
				// 舞台每拍都要重绘，用封面缓存里的模糊图；无封面的渐变本身就是平滑的。
				useMaterial = false
			}
			// MV 已经是背景了，封面背景不再画，免得把视频盖住。
			if !video {
				a.backdrop(shown, tint, useMaterial)
			}
			style := a.settings.CoverBackdropStyle
			if a.settings.Fog {
				style = defaultCoverBackdropStyle()
			}
			radius := 80 * clamp01(float32(style.Blur/100))
			blur := a.settings.CoverBackdrop && useMaterial && radius > 0
			switch {
			case pane == paneStage && a.settings.CoverBackdrop:
				// 律动舞台无左侧卡片，轻柔模糊底层封面并压低亮度，避免封面细节与大字歌词争夺视线。
				shade := ui.Box().Key("np-stage-blur").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Background(mygostyle.RGBA(8, 9, 13, 0.24*style.shadeScale()))).PassThrough(true)

				if blur {
					shade.Material(glass.Blur{Radius: radius * 0.65})
				}
			case blur && !video:
				// blur.go 只读取 Mask.From/To 端点透明度；从窗口 26% 处向右侧歌词区渐进模糊，保留左侧清晰封面光影。
				ui.Box().Key("np-pane-blur").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(w*0.26), mygostyle.Right(0), mygostyle.Bottom(0)).PassThrough(true).
					Material(glass.Blur{Radius: radius, Mask: &ui.LinearGradient{From: mygostyle.Transparent, To: mygostyle.RGB(0, 0, 0), Angle: 90}})
			}
		})
		// Over the backdrop, which is positioned too: positioned elements
		// paint over those in the flow.
		body := ui.Column().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0))
		if video {
			// 正文的空白区要把指针事件交给画面，歌词和按钮仍可操作。
			body.PassThrough(true)
		}
		body.Children(func() { a.nowPlayingBody(pane, video, tr, art, accent, w, h, pointerIn) })
		if a.mvShown() {
			if label := a.mvFailureLabel(tr); label != "" {
				ui.Row().Key("mv-failure").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(24), mygostyle.Bottom(84), mygostyle.Height(36)).Children(func() {
					pillButton(iconVideo, label, mygostyle.RGBA(8, 11, 16, 0.72), white.Alpha(0.9)).Key("mv-failure-open").Label(label).OnClick(func() {
						a.openMVDialog(tr)
					})
				})
			}
		}
	})
}

// mvLayer 画 MV 背景与暗色遮罩，遮罩的形状照 ECHO：
// 横向两边重、中间轻，纵向从上到下渐深，让歌词落在画面较暗的区域上。
func (a *app) mvLayer(tr *music.Track, w, h float32) {
	a.watchMV(tr)
	if a.mv.player == nil && a.mv.frame == nil {
		return
	}
	if a.mv.panKey != a.mv.key || a.mv.panSize.X != w || a.mv.panSize.Y != h {
		a.mv.panKey = a.mv.key
		a.mv.panSize = ui.Point{X: w, Y: h}
		a.mv.pan = ui.Point{X: float32(a.settings.MVPanX) * w / 100, Y: float32(a.settings.MVPanY) * h / 100}
	}
	scale := float32(a.settings.MVScale / 100)
	// 只允许在放大后多出的范围内移动，避免拖出空边。
	bounds := &ui.Rect{X: -w * (scale - 1) / 2, Y: -h * (scale - 1) / 2, W: w * (scale - 1), H: h * (scale - 1)}
	ui.Box().Key("mv-background").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Overflow(mygostyle.Clip)).Children(func() {
		var picture ui.Element
		if a.mv.player != nil {
			picture = ui.Video(a.mv.player).Fit(ui.Cover).Key("mv-picture")
		} else {
			picture = ui.Image(a.mv.frame).Fit(ui.Cover).Key("mv-picture")
		}
		pan := ui.NewSignal(a.mv.pan)
		picture.Label(T("MV picture")).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Blur(float32(a.settings.MVBlur)), mygostyle.Scale(scale)).
			Draggable(pan, ui.DraggableOptions{Bounds: bounds, Rigid: true, OnDragEnd: func(ui.Point) {
				if w <= 0 || h <= 0 {
					return
				}
				a.mv.pan = pan.Peek()
				panX, panY := float64(a.mv.pan.X/w*100), float64(a.mv.pan.Y/h*100)
				if panX != a.settings.MVPanX || panY != a.settings.MVPanY {
					a.settings.MVPanX, a.settings.MVPanY = panX, panY
					if err := a.settings.save(); err != nil {
						a.toast = T("Could not save display preferences")
					}
				}
			}})
	})
	if brightness := float32(a.settings.MVBrightness); brightness != 100 {
		// shortcut: 叠层近似亮度，MyGo 提供视频色彩滤镜后可改为逐像素调节。
		tint, opacity := mygostyle.RGB(0, 0, 0), (100-brightness)/100
		if opacity < 0 {
			tint, opacity = white, -opacity*0.75
		}
		ui.Box().Key("mv-brightness").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Background(tint.Alpha(opacity))).PassThrough(true)
	}
	// 遮罩画在视频上、正文下：0.42 只是暗色主题的下限，不是整体盖一层灰。
	ui.Box().Key("mv-shade").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0)).PassThrough(true).
		Draw(func(p *ui.Painter, r ui.Rect) {
			// ECHO 的横向遮罩是 0.72/0.42/0.62，但它在浏览器里是两层叠加后的
			// 透明度合成。MyGo 里两层叠画会更重，直接按合成后的单层画。
			p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: mygostyle.RGBA(8, 11, 16, 0.42), At: 0},
				{Color: mygostyle.RGBA(8, 11, 16, 0.18), At: 0.48},
				{Color: mygostyle.RGBA(8, 11, 16, 0.3), At: 1},
			}}, 0)
			p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: mygostyle.RGBA(8, 11, 16, 0.12), At: 0},
				{Color: mygostyle.RGBA(8, 11, 16, 0.4), At: 1},
			}}, 0)
		})
	if a.settings.MVOverlay > 0 {
		ui.Box().Key("mv-overlay").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Background(mygostyle.RGBA(0, 0, 0, float32(a.settings.MVOverlay/100)))).PassThrough(true)

	}
}

// 歌曲与播客能打开的页签不同。先确定可用页签，再让背景、按钮和正文共用同一结果。
func (a *app) availablePane(tr *music.Track, pane int) int {
	if tr == nil {
		return pane
	}
	episode := tr.ShowID != ""
	if pane == paneComments && !a.trackLib(tr).can("comments") {
		return a.upNextPane()
	}
	if pane == paneMV && (!a.settings.MVBackground || episode) {
		pane = a.lyricsPaneChosen()
	}
	if !episode {
		if pane == paneShow || pane == paneCaptions {
			return a.lyricsPaneChosen()
		}
		return pane
	}
	switch {
	case pane == paneWall:
		return paneQueue
	case pane == paneStage || pane == paneLyrics && !a.trackLib(tr).can("lyrics"):
		if a.captionsOn() && a.captionsShown() {
			return paneCaptions
		}
		return paneShow
	case pane == paneCaptions && !a.captionsShown():
		return paneShow
	}
	return pane
}

func (a *app) nowPlayingBody(pane int, video bool, tr *music.Track, art *artwork, accent mygostyle.Color, w, h float32, pointerIn *ui.Signal[bool]) {
	pl := a.pl
	a.commentsFor(tr)
	if pane != paneQueue {
		a.queueAt = -1
	}
	if pane != paneWall {
		// 离开墙时收起大卡和未完成的动画，回来重新从当前歌铺开。
		// 帧时钟也归零，别把离开的时长当成一帧算进镜头。
		ws := &a.wallState
		ws.expanded, ws.drag, ws.hover = false, nil, wallRef{}
		ws.anims, ws.followNow, ws.last = nil, false, time.Time{}
		ws.followAt, ws.cardAt = time.Time{}, time.Time{}
		ws.lyricAt, ws.lyricSeen, ws.exits = time.Time{}, false, nil
		ws.lyricCur, ws.lyricPrev = -1, -1
	}
	// MV 是独立页签：只有选中它时，视频才成为主体。
	if pane == paneMV {
		a.mvBody(tr, accent, w, h, pointerIn, video)
		return
	}
	{
		webStage := pane == paneStage && a.mountWebStage(tr, w)
		if pane == paneStage {
			if !webStage {
				ui.Column().Key("native-stage").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0)).
					Children(func() { a.stage(tr, accent) })
			}
			// 首帧遮罩期间先不建播控，避免加载页后面的控件被无窗口测试和辅助技术先看到。
			if !a.stageWeb.open || a.stageWeb.failed || a.stageWeb.presented {
				a.stageControlLayers(tr, art, accent, w)
			}
			return
		}
		// 墙的关闭条在墙之后绘制，普通播放页保留顶部的布局占位。
		if pane != paneWall {
			a.npClose(pointerIn, false)
		}
		if pane == paneWall {
			// The wall takes the whole view too, under the song playing.
			a.wallPane(tr, art, accent, w, h, pointerIn)
			return
		}
		side := float32(math.Min(float64(w)*0.36, 440))
		// The cover leaves room above it for the tabs, starting as far
		// under them as the wall's song does.
		coverSize := max(96, min(side, h-414))
		// The column is as wide as the cover, for the cover, what plays
		// and the tabs over it to start at one edge, but wide enough for
		// the controls.
		side = max(coverSize, 280)
		padX := npSideX(w)
		a.npRise(reveal(npTabsRow(w), pointerIn), 0).Children(func() {
			a.paneTabs()
			if tr.ShowID == "" {
				a.lyricDisplayButton(tr)
				a.lyricTimingButton(tr)
			}
		})
		ui.Row().Style(mygostyle.Grow(1), mygostyle.Padding(0, padX, 44, padX), mygostyle.Gap(72), mygostyle.Align(mygostyle.Stretch)).Children(func() {
			ui.Column().Style(mygostyle.Width(side), mygostyle.Gap(0)).Children(func() {
				// The column sits in the middle of its room, but never
				// closer to the tabs than npCoverTop: what shows only at
				// times, such as the radio's chip over the title, would
				// lift the cover up against them, so it pushes the
				// controls down into the room under them instead.
				ui.Box().Key("over-cover").Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinHeight(npCoverTop))
				// The cover flies out of the bar's as Now Playing opens.
				a.npMorph(ui.Box().Key("cover-morph").Style(mygostyle.Width(coverSize), mygostyle.Height(coverSize), mygostyle.AlignSelf(mygostyle.Start))).Children(func() {
					if w >= 960 && coverSize >= 236 {
						sleeveRecord(coverSize, 46)
					}
					a.npCover(func() *artwork { return art }, func() float32 { return coverSize }, func() mygostyle.Color { return accent })
				})

				// 播控直接排在封面下方，保留整列宽度给歌名与进度。
				ctrl := a.npRise(ui.Column().Key("np-controls").Style(mygostyle.Margin(20, 0, 0, 0)), 1)
				ctrl.Children(func() {
					ui.Row().Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.Margin(0, 0, 12, 0)).Children(func() {
						ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(4)).Children(func() {
							ui.DynamicOn(a.ps.radio.Get, func(r string) {
								if r != "" {
									a.radioChip(r)
								}
							})
							ui.Text(tr.Name).Style(mygostyle.FontSize(23), mygostyle.FontWeight(700), mygostyle.LetterSpacing(-0.3), mygostyle.SingleLine(true))
							a.artistLinks(tr, white.Alpha(0.65), white, true).Style(mygostyle.FontSize(14.5), mygostyle.SingleLine(true))
						})
						a.likeButton(tr, 21, white.Alpha(0.75))
						a.saveCoverButton("np-save-cover", tr, 21, white.Alpha(0.75))
						a.songMenu(tr, 21, white.Alpha(0.75)).Style(mygostyle.Margin(0, -8, 0, 0))
					})
					a.scrubber(&a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
					// As tall with the quality's badge as without it: the badge goes
					// while the next song loads, and the column would move with it.
					ui.Row().Style(mygostyle.Height(16), mygostyle.Align(mygostyle.Center)).Children(func() {
						ui.Text(func() string { return clock(a.ps.pos.Get()) }).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.55)))
						ui.Spacer()
						fb := pl.Feedback()
						a.syncPlaybackDetailsState(tr, fb)
						if fb.Failure != "" || fb.Stage != "" || pl.Loading() {
							sub, isErr := a.playbackStatusText(fb)
							fg, bg := white.Alpha(0.85), white.Alpha(0.12)
							if isErr {
								fg, bg = mygostyle.Hex("#f5d58a"), mygostyle.Hex("#f5d58a").Alpha(0.16)
							}
							a.playbackDetailsTrigger("np", tr, fb, fg, bg, sub, false, true, true)
							a.playbackSwitchButton(tr, fb, fg, bg)
							a.alternativeButton(tr, fb, fg, bg)
						} else if st := pl.Stream(); st != nil {
							if outcome := a.playbackOutcomeText(tr, st, fb); outcome != "" {
								fg, bg := white.Alpha(0.75), white.Alpha(0.1)
								if st.Quality == "lossless" || st.Type == "flac" || st.Type == "wav" {
									fg, bg = mygostyle.Hex("#f5d58a"), mygostyle.Transparent
								}
								a.playbackDetailsTrigger("np", tr, fb, fg, bg, outcome, false, true, true)
							}
						}
						ui.Spacer()
						ui.Text(func() string {
							if a.ps.loading.Get() && pl.Feedback().Stage == "" {
								return T("Buffering…")
							}
							return "-" + clock(a.ps.dur.Get()-a.ps.pos.Get())
						}).Style(mygostyle.FontSize(11), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(white.Alpha(0.55)))
					})
					ui.Box().Style(mygostyle.Margin(10, 0, 12, 0)).Children(func() {
						a.transport(white, white.Alpha(0.65), accent, 27)
					})
					// 窄窗口下音量、倍速、音色、定时放不进一行：换行，别画到卡片外面。
					ui.Row().Style(mygostyle.Wrap(true), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center), mygostyle.Gap(8)).Children(func() {
						a.volumeSlider(white.Alpha(0.75), white.Alpha(0.18), min(168, side-172))
						a.speedButton("np", white.Alpha(0.75), true, true)
						a.voiceButton("np", white.Alpha(0.75), true, true)
						a.sleepTimerButton("np", white.Alpha(0.75), true, true)
					})
				})
				ui.Box().Key("under-controls").Style(mygostyle.Grow(1), mygostyle.Basis(0))
			})

			content := ui.Column().Key("pane").Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0))
			a.npRise(content, 2)
			content.Children(func() {
				// The pane starts where the cover does as tall as its room,
				// below the tabs, which start level with the pane's top: they
				// come and go with the pointer, so they sit out of the flow,
				// never over it. In a tall window, where the cover sinks into
				// the middle of its column, the pane stays up there: level
				// with the cover, it left the top of the window empty, cutting
				// off the lines before the one sung.
				ui.Box().Style(mygostyle.Height(npCoverTop))
				a.npZoomFusion(pane, func() {
					switch pane {
					case paneLyrics:
						a.lyricsPane(tr, h)
					case paneComments:
						a.commentsPane(tr)
					case paneShow:
						a.showPane(tr)
					case paneCaptions:
						a.captionsPane(tr)
					default:
						a.queuePane()
					}
				})
			})
		})
	}
}

// mvBody 是 MV 开启时的正文：歌词居中单列，底部一条纯色控制条。
// 不用玻璃模糊：视频逐帧变化，实时模糊会糊成噪点且更费。
func (a *app) mvBody(tr *music.Track, accent mygostyle.Color, w, h float32, pointerIn *ui.Signal[bool], video bool) {
	// 观看模式默认藏起所有控件和歌词；普通模式仍跟随指针进出窗口。
	controls := pointerIn
	if a.mv.watching {
		controls = ui.NewSignal(a.mv.controls)
	}
	// 点击层放在控件之前：点画面切换显隐，控件在上层仍可正常操作。
	if a.mv.watching {
		ui.Box().Key("mv-watch-toggle").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0)).
			OnClick(func() { a.mv.controls = !a.mv.controls; bump(a.mvRev) })
	}
	showChrome := !a.mv.watching || a.mv.controls
	if showChrome {
		// 顶部保留关闭按钮，不另加标题行，让画面尽量干净。
		a.npRise(ui.Row().Style(mygostyle.Height(topBar()), mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center)).DragWindow(), 0).Children(func() {
			reveal(ui.Box().Key("close-reveal"), controls).Children(func() {
				closeBtn := iconButton(iconDown, 18, white.Alpha(0.8), T("Close")).Key("close")
				closeBtn.OnClick(func() {
					a.nowPlaying.Set(false)
				})
			})
		})
		a.npRise(reveal(npTabsRow(w), controls), 0).Children(func() {
			a.paneTabs()
			a.mvButton(tr, video)
		})
	}
	// 观看模式强制隐藏歌词；退出后恢复用户自己的「隐藏 MV 歌词」设置。
	if !a.mv.watching && (!a.settings.MVHideLyrics || !video) {
		// 歌词列居中，最大 620px；顶栏 72px，底部控制条 72px。
		ui.Column().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(72), mygostyle.Left(max((w-620)/2, 24)), mygostyle.Width(min(w-48, 620)), mygostyle.Bottom(72)).Children(func() {
			a.npZoomFusion(paneMV, func() {
				a.lyricsPane(tr, h)
			})
		})
	}
	if showChrome {
		// 底部控制条：纯色暗调，歌名在左，播控在右，一条细白边分界。
		ui.Row().Key("mv-bar").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Bottom(0), mygostyle.Height(72), mygostyle.Padding(0, 24), mygostyle.Align(mygostyle.Center), mygostyle.Gap(16), mygostyle.Background(mygostyle.RGBA(6, 8, 12, 0.5))).
			Children(func() {
				ui.Column().Style(mygostyle.Gap(2)).Children(func() {
					ui.Text(tr.Name).Style(mygostyle.FontSize(16), mygostyle.FontWeight(700), mygostyle.SingleLine(true))
					ui.Text(tr.ArtistNames()).Style(mygostyle.FontSize(12), mygostyle.TextColor(white.Alpha(0.6)), mygostyle.SingleLine(true))
				})
				ui.Spacer()
				a.transport(white, white.Alpha(0.5), accent, 24)
			})
	}
}

// npZoomFusion 让窗格切换有个过渡：画面型窗格缩放加模糊，列表型窗格短位移淡入。
// 只在切换期间请求帧。减少动效时直接到位。
func (a *app) npZoomFusion(pane int, fn func()) {
	c := ui.Current()
	prev := a.npPrevPane
	a.npPrevPane = pane

	wrap := ui.Column().Style(mygostyle.Grow(1))
	if pane == prev || a.npT.Peek() < 1 || c.Preferences().ReduceMotion {
		wrap.Children(func() { ui.Column().Key(pane).Style(mygostyle.Grow(1)).Children(fn) })
		return
	}

	// 父视图随页签重建，首帧不会自动播放 Enter。位移只绑定到当前窗格。
	visual := func(p int) bool { return p == paneLyrics || p == paneStage || p == paneWall || p == paneMV }
	zoom := visual(pane) && visual(prev)
	anim := ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut}
	if zoom {
		anim = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond, Bounce: 0.1}}
	}
	entrance := ui.NewAnimated(0, anim)
	ui.Watch(a.npPane.Get, func(current, _ int) {
		if current == pane {
			entrance.Set(1)
		}
	})
	wrap.Style(ui.LiveOpacity(func() float32 { return clamp01(entrance.Get()) }))
	if zoom {
		wrap.Style(mygostyle.Scale(func() float32 { return 0.95 + 0.05*entrance.Get() }), mygostyle.Blur(func() float32 { return 4 * (1 - clamp01(entrance.Get())) }))
	} else {
		wrap.Style(mygostyle.Y(func() float32 { return 4 * (1 - entrance.Get()) }))
	}
	wrap.Children(func() { ui.Column().Key(pane).Style(mygostyle.Grow(1)).Children(fn) })
}

// npMaxWidth is how wide the cover and the pane beside it go, at most.
const npMaxWidth = 1280

// npSideX is how far in from the sides of a view w wide the cover and the
// pane beside it are: in a wide window they keep together in the middle,
// rather than the pane taking all the width the cover leaves.
func npSideX(w float32) float32 {
	return max(72, (w-npMaxWidth)/2)
}

// npTabsHeight is how tall the row of Now Playing's tabs is, for what is
// under it to start below it.
const npTabsHeight = 32

// npCoverTop is how far under the strip along the top Now Playing's cover
// starts, at the least, and the pane beside it: clear of the tabs over
// them. It is where the cover starts as tall as its room.
const npCoverTop = npTabsHeight + 22

// npTabsRow is the row of Now Playing's tabs, in the same place for every
// pane, so that they stay put going from one to another: at the top, level
// with the cover's left. They start from the left, so that only the last,
// the comments, moves as its count changes.
// npClose 是顶部的拖动条和关闭按钮：overlay 时绝对定位，浮在铺满整窗的
// 墙上面，不占布局；否则占住顶部一行，让下面的内容从它下面开始。
func (a *app) npClose(pointerIn *ui.Signal[bool], overlay bool) {
	row := ui.Row()
	if overlay {
		row = row.Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0))
	}
	height := topBar()
	stage := a.npPane.Peek() == paneStage
	if stage {
		height = a.stageControlTop()
	}
	row = row.Style(mygostyle.Height(height)).Style(mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center))
	if !stage || !a.stageControls.fullScreen {
		row.DragWindow()
	}
	a.npRise(row, 0).Children(func() {
		reveal(ui.Box().Key("close-reveal"), pointerIn).Children(func() {
			fg := white.Alpha(0.85)
			light := a.stageChromeLight()
			if light {
				fg = a.stagePalette.ink.primary
			}
			closeBtn := iconButton(iconDown, 18, fg, T("Close")).Key("close")
			if light {
				closeBtn = a.npStageGlassControl(closeBtn)
			} else {
				closeBtn = npGlassControlDark(closeBtn)
			}
			closeBtn.OnClick(func() {
				a.nowPlaying.Set(false)
			})
		})
	})
}

func npTabsRow(w float32) ui.Element {
	return npTabsRowAt(w, topBar())
}

func npTabsRowAt(w, top float32) ui.Element {
	// 整行浮在正文之上：待播清单的二级菜单挂在页签下面，不能被后面的列表盖住。
	return ui.Row().Key("tabs").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(top), mygostyle.Left(npSideX(w)), mygostyle.Height(npTabsHeight), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center))
}

// reveal fades e in while the pointer is in the window, and out when it
// leaves.
func reveal(e ui.Element, shown *ui.Signal[bool]) ui.Element {
	op := ui.AnimateTo(func() float32 {
		if shown.Get() {
			return 1
		}
		return 0
	}, ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true})
	return e.Style(ui.LiveOpacity(op))
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows what an
// episode is about in place of either.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneComments
	paneShow
	paneCaptions
	paneWall
	paneMV
)

// npTab is a tab of Now Playing: its pane, and what it says.
type npTab struct {
	pane  int
	label string
}

// npTabs returns the tabs of Now Playing, in order, for what plays: ⌘1
// chooses the first, ⌘2 the second, and on.
func (a *app) npTabs() []npTab {
	tr := a.pl.Current()
	var tabs []npTab
	if tr != nil && tr.ShowID != "" {
		tabs = []npTab{{paneShow, T("About")}}
		// 来源自己给了逐句歌词（如番茄听书），就多一个歌词页签；
		// 没有的来源维持原样，只显示简介与本地转写。
		if a.trackLib(tr).can("lyrics") {
			tabs = append(tabs, npTab{paneLyrics, T("Lyrics")})
		}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, T("Captions")})
		}
		tabs = append(tabs, npTab{paneQueue, T("Up Next")})
	} else {
		tabs = []npTab{{paneLyrics, T("Lyrics")}, {paneStage, T("Stage")}}
		if a.settings.MVBackground {
			tabs = append(tabs, npTab{paneMV, T("MV")})
		}
		// 待播清单和海报墙合并成一个页签：墙是待播清单的第二种模式，
		// 不再单独占一格，页签数量也不随墙模式变化。
		tabs = append(tabs, npTab{paneQueue, T("Up Next")})
	}
	if tr != nil && a.trackLib(tr).can("comments") {
		tabs = append(tabs, npTab{paneComments, T("Comments")})
	}
	return tabs
}

// npGlassControl 是按钮型半透明胶囊：按下轻微生长，减少动效时 MyGo 直接跳到终态。
func npGlassControl(e ui.Element) ui.Element {
	return e.Style(mygostyle.Radius(999)).
		Material(forcedGlass{interactive: true}).
		Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(white.Alpha(0.14)))
}

// npGlassControlDark 是浮在深色封面上的顶部按钮用的暗底胶囊，避免浅底发白。
func npGlassControlDark(e ui.Element) ui.Element {
	return e.Style(mygostyle.Radius(999)).
		Material(forcedGlass{interactive: true, dark: true}).
		Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(white.Alpha(0.14)))
}

func (a *app) stageChromeLight() bool {
	bg := a.stagePalette.ink.bg
	return a.npPane.Get() == paneStage && bg.A != 0 && stageLuminance(bg) > 0.179
}

func (a *app) npStageGlassControl(e ui.Element) ui.Element {
	e = npGlassControl(e)
	if a.stageChromeLight() {
		e.Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(a.stagePalette.ink.primary.Alpha(0.16)))
	}
	return e
}

// npStageControlText 是舞台控件的文字色：指针在上面时纯白，否则略淡。
func (a *app) npStageControlText(hot *ui.Signal[bool]) mygostyle.Color {
	if a.stageChromeLight() {
		return a.stagePalette.ink.primary
	}
	if hot.Get() {
		return white
	}
	return white.Alpha(0.82)
}

// paneTabs 照 ToolNest segmentedControl 做：等宽段 + 弹簧滑移的白色高亮胶囊。
// 高亮位置只由 npPane 的索引驱动，不绑定分段控件的可变选中值，避免二者打架。
func (a *app) paneTabs() {
	c := ui.Current()
	tabs := a.npTabs()
	pane := a.npPane.Peek()
	selected := 0
	for i, t := range tabs {
		// 墙模式没有自己的页签，高亮仍停在待播清单那一格。
		if t.pane == pane || (t.pane == paneQueue && pane == paneWall) {
			selected = i
			break
		}
	}

	theme := c.Theme()
	lightStage := a.stageChromeLight()
	ink := a.stagePalette.ink
	size := float32(13)
	const inset = 2
	segW := float32(58)
	for _, t := range tabs {
		w := c.ShapeText(t.label, mygostyle.Of(mygostyle.FontSize(size), mygostyle.FontWeight(600)), 0).Width
		segW = max(segW, w+22)
	}

	track := ui.Row().Key("np-tabs-pill").Style(mygostyle.Width(segW*float32(len(tabs))+2*inset), mygostyle.Height(30), mygostyle.NoShrink(true), mygostyle.Gap(0), mygostyle.Padding(inset), mygostyle.Radius(15), mygostyle.Background(mygostyle.Hex("#ffffff").Alpha(0.1))).FocusRing(false)
	if lightStage {
		track.Style(mygostyle.Background(ink.primary.Alpha(0.08)))
	} else if theme.Dark {
		track.Style(mygostyle.Background(mygostyle.Hex("#000000").Alpha(0.16)))
	}
	// 胶囊位置用弹簧滑移，切换页签时从旧位置平滑滑到新位置。
	position := ui.AnimateTo(func() float32 { return float32(selected) },
		ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond}})
	track.Draw(func(p *ui.Painter, bounds ui.Rect) {
		pill := ui.Rect{X: bounds.X + inset + position.Peek()*segW, Y: bounds.Y + inset,
			W: segW, H: bounds.H - 2*inset}
		fill := mygostyle.Hex("#ffffff").Alpha(0.92)
		if theme.Dark && !lightStage {
			fill = mygostyle.Hex("#ffffff").Alpha(0.22)
		}
		p.Fill(pill, fill, 13)
	})
	track.Children(func() {
		for i, t := range tabs {
			tab := t
			seg := ui.ButtonBase().Key(tab.pane).Style(mygostyle.Width(segW), mygostyle.Height(26), mygostyle.NoShrink(true), mygostyle.Radius(13), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).FocusRing(false)
			fg := white.Alpha(0.75)
			if lightStage {
				fg = ink.secondary
				if i == selected {
					fg = readableOn(white, ink.primary)
				}
			} else if i == selected {
				if theme.Dark {
					fg = white
				} else {
					fg = mygostyle.Hex("#282a30")
				}
			}
			seg.Children(func() {
				if tab.pane != paneComments {
					ui.Text(tab.label).Style(mygostyle.FontSize(size), mygostyle.FontWeight(600), mygostyle.TextColor(fg), mygostyle.SingleLine(true))
					return
				}
				n, text := a.commentCount(), ""
				if n > 0 {
					text = " " + count(n)
				}
				ui.Text(tab.label).Style(mygostyle.FontSize(size), mygostyle.FontWeight(600), mygostyle.TextColor(fg))
				rollCount(&a.tabCount, n, text, fg)
			})
			// 待播清单合并了墙：悬停这一格，在它下面浮出两种模式。
			if tab.pane == paneQueue {
				a.upNextModes(seg, segW)
			}
			seg.OnClick(func() {
				a.choosePane(tab.pane)
			})
		}
	})
}

// npModeKey keys a mode of the Up Next tab's menu.
type npModeKey int

// npModeMenuHeight is how tall the Up Next tab's menu is, for the pointer
// going off the tab onto it to keep it open.
const npModeMenuHeight = 2*28 + 2 + 8

// upNextModes floats the Up Next tab's two modes, the list and the wall,
// under it, the one showing checked. It goes over the pane as an overlay:
// the pane's own list would take the pointer after the tab and cover the
// menu. The menu counts as part of the tab, so the pointer going from one
// to the other keeps it open.
func (a *app) upNextModes(seg ui.Element, width float32) {
	c := ui.Current()
	open := ui.NewSignal(false)
	var cancel func()
	// 跨过按钮和浮层之间的缝隙时，允许指针进入菜单。
	stayOpen := func(in bool) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if in {
			open.Set(true)
		} else {
			cancel = c.After(120*time.Millisecond, func() { open.Set(false) })
		}
	}
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	seg.OnHover(stayOpen)
	ui.Show(open, func() {
		at := seg.Bounds()
		// 菜单按两种模式里更长的文字取宽，别把「列表模式」截成「List mo…」。
		modeW := width
		for _, label := range []string{T("List mode"), T("Wall mode")} {
			tw := c.ShapeText(label, mygostyle.Of(mygostyle.FontSize(12.5), mygostyle.FontWeight(600)), 0).Width
			modeW = max(modeW, tw+60) // 模式图标 14 + 两处间距 12 + 打勾 13 + 左右内边距 16，再留一点余量
		}
		ui.Overlay(func() {
			iconInk, textInk, checkInk := white.Alpha(0.7), white.Alpha(0.86), white
			edge, hover := white.Alpha(0.14), white.Alpha(0.14)
			menu := ui.Column().Key("np-modes").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(at.X-2), mygostyle.Top(at.Y+24), mygostyle.Width(modeW+8), mygostyle.Padding(4), mygostyle.Gap(1), mygostyle.Radius(12), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -10, Color: mygostyle.RGBA(0, 0, 0, 0.45)}))
			if a.stageChromeLight() {
				ink := a.stagePalette.ink
				iconInk, textInk, checkInk = ink.secondary, ink.primary, ink.primary
				edge, hover = ink.primary.Alpha(0.14), ink.primary.Alpha(0.09)
				menu.Style(mygostyle.Background(ink.bg))
			} else {
				menu.Material(forcedGlass{})
			}
			menu.OnHover(stayOpen).Style(mygostyle.BorderWidth(1), mygostyle.BorderColor(edge))
			menu.Children(func() {
				for _, m := range []struct {
					pane  int
					label string
					icon  *ui.SVG
				}{
					{paneQueue, T("List mode"), iconQueue},
					{paneWall, T("Wall mode"), iconWall},
				} {
					pane, label, icon := m.pane, m.label, m.icon
					hot := ui.NewSignal(false)
					row := ui.ButtonBase().Key(npModeKey(pane)).Style(mygostyle.Height(28), mygostyle.Padding(0, 8), mygostyle.Radius(8), mygostyle.Align(mygostyle.Center), mygostyle.Gap(6)).FocusRing(false).OnHover(hot.Set)
					row.Style(mygostyle.Background(ui.AnimateColorTo(func() mygostyle.Color {
						if hot.Get() {
							return hover
						}
						return mygostyle.Transparent
					}, ui.Animation{Duration: 120 * time.Millisecond}).Get))
					chosen := a.npPane.Peek() == pane
					row.Children(func() {
						// 两种模式都带自己的图标；打勾留在选中项的右边。
						ui.Icon(icon).Style(mygostyle.Width(14), mygostyle.Height(14), mygostyle.TextColor(iconInk))
						ui.Text(label).Style(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(textInk), mygostyle.SingleLine(true))
						if chosen {
							ui.Icon(iconCheck).Style(mygostyle.Width(13), mygostyle.Height(13), mygostyle.TextColor(checkInk))
						}
					})
					row.OnClick(func() {
						open.Set(false)
						a.chooseUpNext(pane)
					})
				}
			})
		})
	})
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song.
func (a *app) choosePane(i int) {
	// 待播清单按上次记下的模式打开：选过墙就直接进墙。
	if i == paneQueue {
		i = a.upNextPane()
	}
	if i == paneStage {
		a.stageControls.wake = true
	}
	a.npPane.Set(i)
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
}

// upNextPane 是「待播清单」该进的模式：记住上次选的墙或列表；播客没有
// 墙，只能看列表。
func (a *app) upNextPane() int {
	if a.settings.WallMode {
		if tr := a.pl.Current(); tr != nil && tr.ShowID == "" {
			return paneWall
		}
	}
	return paneQueue
}

// chooseUpNext 从二级菜单选待播清单的模式，并记住它：下次点页签照这个
// 模式打开。选列表也要记，否则关不掉墙的默认。
func (a *app) chooseUpNext(pane int) {
	if a.settings.WallMode != (pane == paneWall) {
		a.settings.WallMode = pane == paneWall
		a.settings.save()
	}
	a.npPane.Set(pane)
}

// radioChip says which radio plays, over the title: a click on it, or on
// its cross, leaves the radio, playing on the song.
func (a *app) radioChip(name string) {
	exit := Tf("Leave %s", radioLabel(name))
	hot := ui.NewSignal(false)
	chip := ui.ButtonBase().Key("radio-chip").Style(mygostyle.Gap(5), mygostyle.Padding(3, 6, 3, 8), mygostyle.Margin(0, 0, 4, -8), mygostyle.Radius(999), mygostyle.Align(mygostyle.Center), mygostyle.AlignSelf(mygostyle.Start)).FocusRing(false).Label(exit).Tooltip(exit).OnHover(hot.Set)
	chip.Style(
		mygostyle.Background(ui.AnimateColorTo(func() mygostyle.Color {
			if hot.Get() {
				return white.Alpha(0.12)
			}
			return mygostyle.Transparent
		}, ui.Animation{Duration: 120 * time.Millisecond}).Get),
		mygostyle.TextColor(func() mygostyle.Color {
			if hot.Get() {
				return white.Alpha(0.85)
			}
			return white.Alpha(0.6)
		}),
	)
	chip.Children(func() {
		ui.Icon(iconRadio).Style(mygostyle.Width(12), mygostyle.Height(12))
		ui.Text(radioLabel(name)).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(700), mygostyle.LetterSpacing(0.3))
		ui.Icon(iconX).Style(mygostyle.Width(11), mygostyle.Height(11), mygostyle.Opacity(func() float32 {
			if hot.Get() {
				return 1
			}
			return 0.5
		}))
	})
	chip.OnClick(func() {
		a.exitRadio()
	})
}

// stageBar is the slim bar along the foot of the stage: what plays, where
// it is, and the controls.
func (a *app) stageBar(tr *music.Track, art *artwork, accent mygostyle.Color) {
	pl := a.pl
	ink := a.stagePalette.ink
	statusInk, outcomeInk, gold := white.Alpha(0.85), white.Alpha(0.75), mygostyle.Hex("#f5d58a")
	if a.stageChromeLight() {
		statusInk, outcomeInk, gold = ink.secondary, ink.secondary, readableOn(ink.bg, mygostyle.Hex("#875212"))
	}
	fill := white.Alpha(0.9)
	if ink.bg.A != 0 {
		fill = ink.accent
	}
	bg := ink.bg
	if bg.A == 0 {
		bg = mygostyle.Hex("#0b0b0d")
	}
	// 播控浮在正文上方，用实底挡住位于底部的译文，保持按钮和时间清晰。
	bar := ui.Column().Style(mygostyle.Padding(0, 48, 28, 48), mygostyle.Gap(10), mygostyle.Background(bg))
	bar.Children(func() {
		a.npRise(a.scrubber(&a.npScrub, ink.primary.Alpha(0.18), fill, 14, accent.Mix(white, 0.35)), 2)
		ui.Row().Style(mygostyle.Gap(14), mygostyle.Align(mygostyle.Center)).Children(func() {
			ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
				bmp := ui.NewMemo(func() *ui.Bitmap { return bitmap(a.art.watch(sized(tr.Album.ImageURL, 600), true)) })
				cov := a.npMorph(ui.Box().Key(tr.ID).Style(mygostyle.Width(44), mygostyle.Height(44)))
				in := artIn(bmp.Get)
				cov.Children(func() { artImage(bmp.Get, a.npRadius(8, 44), in) })
				// All but the cover, which flies to the bar's, fade as the
				// rest of Now Playing does.
				a.npRise(ui.Row().Style(mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)), 3).Children(func() {
					ui.Column().Style(mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
						ui.Text(tr.Name).Style(mygostyle.FontSize(14), mygostyle.FontWeight(700), mygostyle.TextColor(ink.primary), mygostyle.SingleLine(true))
						a.artistLinks(tr, ink.secondary, ink.primary).Style(mygostyle.FontSize(12), mygostyle.SingleLine(true))
					})
					a.likeButton(tr, 17, ink.secondary)
					a.songMenu(tr, 17, ink.secondary).Style(mygostyle.Margin(0, 0, 0, -10))
				})
			})
			a.npRise(ui.Row(), 3).Children(func() { a.transport(ink.primary, ink.secondary, accent, 22) })
			a.npRise(ui.Row().Style(mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Justify(mygostyle.End), mygostyle.Align(mygostyle.Center), mygostyle.Gap(8)), 4).Children(func() {
				fb := pl.Feedback()
				a.syncPlaybackDetailsState(tr, fb)
				if fb.Failure != "" || fb.Stage != "" || pl.Loading() {
					sub, isErr := a.playbackStatusText(fb)
					fg, bg := statusInk, statusInk.Alpha(0.14)
					if isErr {
						fg, bg = gold, gold.Alpha(0.16)
					}
					a.playbackDetailsTrigger("stage", tr, fb, fg, bg, sub, false, true, true)
					a.playbackSwitchButton(tr, fb, fg, bg)
					a.alternativeButton(tr, fb, fg, bg)
				} else if st := pl.Stream(); st != nil {
					if outcome := a.playbackOutcomeText(tr, st, fb); outcome != "" {
						fg, bg := outcomeInk, outcomeInk.Alpha(0.13)
						if st.Quality == "lossless" || st.Type == "flac" || st.Type == "wav" {
							fg, bg = gold, mygostyle.Transparent
						}
						a.playbackDetailsTrigger("stage", tr, fb, fg, bg, outcome, false, true, true)
					}
				}
				ui.Text(clock(pl.Position())+" / "+clock(pl.Duration())).Style(mygostyle.FontSize(11.5), mygostyle.FontFeatures("tnum"), mygostyle.TextColor(ink.secondary))
				a.speedButton("stage", ink.secondary, true, false)
				a.voiceButton("stage", ink.secondary, true, false)
				a.sleepTimerButton("stage", ink.secondary, true, false)
				a.volumeButton(ink.secondary)
			})
		})
	})
}

func lyricWordProgress(pos, start, end time.Duration) float32 {
	return clamp01(float32((pos - start).Seconds() / max(0.05, (end-start).Seconds())))
}

func wordNextWait(words []lyrics.Word, pos time.Duration) time.Duration {
	next := time.Duration(-1)
	for _, w := range words {
		end := max(w.End, w.Start+50*time.Millisecond)
		if pos >= w.Start && pos < end {
			return 50 * time.Millisecond
		}
		if pos < w.Start {
			d := w.Start - pos
			if next < 0 || d < next {
				next = d
			}
		}
	}
	return next
}

func (a *app) lyricsPane(tr *music.Track, h float32) {
	// 歌词逐句推进，靠定时信号让这一块重建，替代旧版每帧重跑视图。
	tick := ui.NewSignal(0)
	ui.Dynamic(func() {
		tick.Get()
		a.ps.lyricsRev.Get()
		a.ps.seekRev.Get()
		a.ps.playing.Get()
		a.lyricsPaneView(tr, h, tick)
	})
}

// lyricsPaneView 画出歌词栏；每次重建都会为下一句或下一条热评预约重建。
func (a *app) lyricsPaneView(tr *music.Track, h float32, tick *ui.Signal[int]) {
	pl := a.pl
	lines, loaded := pl.Lyrics()
	lines = a.displayedLyrics(tr, lines)
	if len(lines) == 0 {
		col := ui.Column().Style(mygostyle.Grow(1))
		if loaded {
			col.Style(mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
		}
		dim, _, quietWait := a.quietShown(tr, lines, loaded)
		scheduleIn(tick, quietWait)
		quietUnder(col, dim)
		col.Children(func() {
			if !loaded {
				lyricsSkeleton(npShimmer())
				return
			}
			ui.Text(T("No lyrics. Enjoy the music.")).Style(mygostyle.FontSize(24), mygostyle.FontWeight(700), mygostyle.TextColor(white.Alpha(0.4)))
		})
		a.quietCard(dim, h*0.18)
		return
	}
	pos := a.lyricPosition()
	cur := lyrics.Index(lines, pos)
	// 下一句开始时重建，静止时也不用一直刷帧。
	if pl.Playing() && cur+1 < len(lines) {
		scheduleIn(tick, lines[cur+1].At-pos+20*time.Millisecond)
	}
	if key := tr.Source + "\x00" + tr.ID; a.lyricTrack != key {
		a.lyricTrack, a.lyricAt = key, -2
		a.lyricScroll = ui.NewScrollState()
	}

	scroll := ui.ScrollView().Key("lyrics").Style(mygostyle.Grow(1), mygostyle.Padding(0, 8, h*0.5, 0)).TrackScroll(a.lyricScroll)
	dim, quiet, quietWait := a.quietShown(tr, lines, loaded)
	scheduleIn(tick, quietWait)
	if dim > 0.98 {
		// Under the hot comment, gone, not drawn faint.
		scroll.Style(mygostyle.Opacity(0)).IgnoreInput(true)
	}
	defer a.quietCard(dim, h*0.18)
	a.timedLines(scroll, func() []lyrics.Line { return lines }, func() int { return cur }, linesStyle{size: 30, weight: 650, lineHeight: 1.3, shadow: a.mvShown(), lyricTiming: true}, func() bool { return quiet }, nil)
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type; quiet nearly hides them, under a hot comment.
type linesStyle struct {
	size        float32
	weight      int
	lineHeight  float32
	quiet       bool
	shadow      bool
	lyricTiming bool // 播客字幕复用此视图，但不能套用歌曲歌词偏移。
}

// timedLines fills scroll with lines that follow the track playing at
// pos: the line at cur lit, and brought to a third of the way down once
// it changes, but none with cur -1 before the first; a click on one seeks
// to it. The lines are held back by lag, how far the glide to the line
// lit has still to go (lyricGlide). foot, if set, follows the lines.
func (a *app) timedLines(scroll ui.Element, linesFn func() []lyrics.Line, curFn func() int, st linesStyle, quietFn func() bool, foot func()) {
	c := ui.Current()
	pl := a.pl
	lineEls := map[int]ui.Element{}

	indices := ui.NewMemoFunc(func() []int {
		n := len(linesFn())
		out := make([]int, n)
		for i := range n {
			out[i] = i
		}
		return out
	}, slices.Equal)

	// Scroll active line to a third of the way down when cur changes.
	scrollToCur := func(cur int) bool {
		box := scroll.Bounds()
		if box.H <= 0 {
			return false
		}
		target := float32(0)
		if cur >= 0 {
			el, ok := lineEls[cur]
			if !ok || !el.Valid() {
				return false
			}
			lb := el.LayoutBounds()
			if lb.H <= 0 {
				return false
			}
			y := ui.Untrack(a.lyricScroll.Y)
			target = lb.Y - box.Y + y - box.H*0.3
		}
		maxY := ui.Untrack(a.lyricScroll.MaxY)
		target = min(max(0, target), maxY)
		a.lyricAt = cur
		a.lyricScroll.ScrollTo(0, target, ui.Smooth)
		return true
	}

	retry := ui.NewSignal(0).OwnedWrite()
	ui.Watch(func() struct {
		cur   int
		n     int
		retry int
	} {
		return struct {
			cur   int
			n     int
			retry int
		}{curFn(), len(linesFn()), retry.Get()}
	}, func(s, _ struct {
		cur   int
		n     int
		retry int
	}) {
		if s.cur == a.lyricAt && a.lyricAt != -2 {
			return
		}
		if !scrollToCur(s.cur) {
			// Not laid out yet: try again on the next frame.
			loop := ui.OnFrame(func(f ui.Frame) bool {
				if scrollToCur(s.cur) {
					return false
				}
				return true
			})
			ui.OnCleanup(loop.Stop)
		}
	})

	black := mygostyle.RGB(0, 0, 0)
	scroll.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: mygostyle.Transparent, At: 0}, {Color: black, At: 0.14}, {Color: black, At: 0.8}, {Color: mygostyle.Transparent, At: 1},
	}}})
	scroll.Children(func() {
		ui.Column().Style(mygostyle.Gap(6)).Children(func() {
			ui.For(indices, func(i int) int { return i }, func(i int) {
				lines := ui.Untrack(linesFn)
				if i >= len(lines) {
					return
				}
				l := lines[i]
				lang := lyrics.Lang(lines)
				hovered := ui.NewSignal(false)
				on := ui.NewMemo(func() bool { return curFn() == i })

				scale := ui.AnimateTo(func() float32 {
					if on.Get() {
						return 1
					}
					return 0.94
				}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}})

				alpha := ui.AnimateTo(func() float32 {
					al := float32(0.36)
					if on.Get() {
						al = 1
					} else if hovered.Get() {
						al = 0.55
					} else if distance := abs32(float32(curFn() - i)); curFn() >= 0 && distance <= 2 {
						if distance == 1 {
							al = 0.68
						} else {
							al = 0.48
						}
					}
					if quietFn != nil && quietFn() {
						// Nearly gone under a hot comment.
						al *= quietFaded
					}
					return al
				}, ui.Animation{Duration: 380 * time.Millisecond, NonMotion: true})

				line := ui.ButtonBase().Key(i).Style(
					mygostyle.Direction(mygostyle.Vertical), mygostyle.Align(mygostyle.Start),
					mygostyle.Padding(10, 12), mygostyle.Radius(12), mygostyle.Gap(6),
					mygostyle.Hover(mygostyle.Background(white.Alpha(0.06))),
					mygostyle.Origin(0, 0.5),
					ui.LivePose(ui.AnimatedPose{Scale: scale}),
				).FocusRing(false).Label(l.Text).OnHover(func(in bool) { hovered.Set(in) })
				lineEls[i] = line
				ui.OnCleanup(func() { delete(lineEls, i) })

				line.Children(func() {
					if st.lyricTiming {
						ui.Box().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(16), mygostyle.Width(3), mygostyle.Height(25), mygostyle.Radius(2), mygostyle.Background(darkPalette.accent), ui.LiveOpacity(func() float32 { return b2f(on.Get()) * alpha.Get() })).PassThrough(true)
					}
					// The line fades at paint time without rebuilding styles.
					text := ui.Column().Style(
						mygostyle.Align(mygostyle.Start), mygostyle.Gap(6),
						ui.LiveOpacity(alpha),
					)
					if st.shadow {
						text.Style(ui.TextShadow(0, 1, 4, mygostyle.RGBA(0, 0, 0, 0.65)))
					}
					text.Children(func() {
						if len(l.Words) > 0 {
							ui.Show(on.Get, func() {
								// The line sung lights up word by word as it is sung.
								wpos := ui.NewSignal(pl.Position()).OwnedWrite()
								wtick := ui.NewSignal(0).OwnedWrite()
								type wordWatch struct {
									playing bool
									quiet   bool
									seek    int
									tick    int
								}
								ui.Watch(func() wordWatch {
									return wordWatch{
										playing: a.ps.playing.Get(),
										quiet:   quietFn != nil && quietFn(),
										seek:    a.ps.seekRev.Get(),
										tick:    wtick.Get(),
									}
								}, func(ws, _ wordWatch) {
									pos := pl.Position()
									if st.lyricTiming {
										pos = a.lyricPosition()
									}
									wpos.Set(pos)
									if !ws.playing || ws.quiet {
										return
									}
									wait := wordNextWait(l.Words, pos)
									if wait < 0 {
										return
									}
									cancel := c.After(wait+5*time.Millisecond, func() {
										wtick.Set(wtick.Peek() + 1)
									})
									ui.OnCleanup(cancel)
								})
								ui.RichText(func() {
									for wi, wd := range l.Words {
										w := wd
										step := ui.NewMemo(func() int {
											lit := clamp01(float32((wpos.Get() - w.Start).Seconds() / max(0.05, (w.End-w.Start).Seconds())))
											return int(lit*20 + 0.5)
										})
										ui.Text(w.Text).Key(wi).Style(mygostyle.TextColor(func() mygostyle.Color {
											return white.Alpha(0.38 + 0.62*float32(step.Get())/20)
										}))
									}
								}).Key("words").Lang(lang).Style(mygostyle.FontSize(st.size), mygostyle.FontWeight(mygostyle.Weight(st.weight)), mygostyle.LineHeight(st.lineHeight), mygostyle.LetterSpacing(-0.4))
							}, func() {
								ui.Text(l.Text).Lang(lang).Style(mygostyle.FontSize(st.size), mygostyle.FontWeight(mygostyle.Weight(st.weight)), mygostyle.LineHeight(st.lineHeight), mygostyle.LetterSpacing(-0.4), mygostyle.TextColor(white))
							})
						} else {
							ui.Text(l.Text).Lang(lang).Style(mygostyle.FontSize(st.size), mygostyle.FontWeight(mygostyle.Weight(st.weight)), mygostyle.LineHeight(st.lineHeight), mygostyle.LetterSpacing(-0.4), mygostyle.TextColor(white))
						}
						if l.Translation != "" {
							ui.Text(l.Translation).Style(mygostyle.FontSize(17), mygostyle.FontWeight(600), mygostyle.TextColor(white.Alpha(0.7)))
						}
					})
				})
				line.OnClick(func() {
					if st.lyricTiming {
						a.seekLyric(l.At)
					} else {
						pl.Seek(l.At)
					}
				})
			})
		})
		if foot != nil {
			foot()
		}
	})
}
func (a *app) queuePane() {
	if a.queueAt < 0 {
		a.queuePaneView.current = 0
	}
	a.playSourceBar()
	a.queueRows(&a.queuePaneView, white)
	a.queueAt = 0
}
