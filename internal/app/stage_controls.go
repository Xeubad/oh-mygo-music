package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

const stageControlsDelay = 2 * time.Second

type stageControlState struct {
	active, over, wake, shown bool
	popup, overlay            bool
	fullScreen                bool
	x, y                      float32
	until                     time.Time
}

func (a *app) stageControlTop() float32 {
	if a.stageControls.fullScreen {
		return 0
	}
	return topBar()
}

func (a *app) setStageFullScreen(full bool) {
	a.stageControls.fullScreen = full
	bump(a.settingsRev)
	a.stageControls.wake = true
	if a.win != nil {
		a.win.SetFullScreen(full)
	}
}

func (a *app) toggleStageFullScreen() {
	a.setStageFullScreen(!a.stageControls.fullScreen)
}

func (a *app) stageBack() {
	if a.closeNowPlayingDrawer() {
		return
	}
	switch {
	case a.stagePanelOpen.Peek() && a.stageTrial != nil && a.stageTrial.expanded:
		a.stageTrial.expanded = false
		bump(a.stageTrialRev)
	case a.stagePanelOpen.Peek():
		a.stagePanelOpen.Set(false)
	case a.stageWeb.settingsOpen:
		a.stageWeb.settingsOpen = false
		bump(a.webStageRev)
	case a.stageControls.fullScreen:
		a.setStageFullScreen(false)
	default:
		a.nowPlaying.Set(false)
	}
	a.stageControls.wake = true
}

func (a *app) updateStageControls(root ui.Element) {
	c := ui.Current()
	s := &a.stageControls
	visible := ensureSignal(&a.controlsVisible)
	popup := ensureSignal(&a.controlsPopup)
	var cancel func()
	stop := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
	ui.OnCleanup(func() {
		a.stageWeb.onPointer = nil
		stop()
	})
	// 弹层和进度拖动期间保留控件，离开控制区后重新计算隐藏时间。
	wake := func() {
		stop()
		s.wake = false
		s.until = c.Now().Add(stageControlsDelay)
		s.shown = !c.WindowHidden().Peek()
		visible.Set(s.shown)
		if !s.shown || s.over || popup.Peek() || s.overlay || ensureSignal(&a.npScrub.held).Peek() {
			return
		}
		cancel = c.After(stageControlsDelay, func() { s.shown = false; visible.Set(false) })
	}
	// WebView 自己接收指针，事件不会冒泡到原生根节点。每次移动都须续期。
	a.stageWeb.onPointer = func() {
		if s.active {
			s.over = false
			wake()
		}
	}
	root.OnPointerMove(func(x, y float32) {
		if !s.active || x == s.x && y == s.y {
			return
		}
		s.x, s.y = x, y
		s.over = y < topBar()+npTabsHeight+16 || y > c.Size().Get().Height-110
		wake()
	}).OnHover(func(in bool) {
		if s.active && !in && s.over {
			s.over = false
			wake()
		}
	})
	root.ObserveInput(func(ev ui.InputEvent) {
		if !s.active {
			return
		}
		if ev.Kind == ui.InputPointerUp {
			// 拖动中指针由滑块捕获，松手时再核对是否仍在控件区。
			s.over = ev.Y < topBar()+npTabsHeight+16 || ev.Y > c.Size().Peek().Height-110
		}
		if ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputPointerUp || ev.Kind == ui.InputKeyDown {
			wake()
		}
	})
	// 输入处理只绑定一次，退出舞台时再撤销预约，不在构建控件时改写可见性。
	type visibility struct{ active, overlay, held, hidden bool }
	ui.Watch(func() visibility {
		active := a.nowPlaying.Get() && a.npPane.Get() == paneStage && a.ps.track.Get() != nil
		if !active {
			return visibility{}
		}
		a.webStageRev.Get()
		overlay := a.stagePanelOpen.Get() || a.npDrawer.Get() != 0 || a.stageWeb.settingsOpen || a.volumeOpen.Get() || a.speedOpen.Get() || a.voiceOpen.Get() ||
			ensureSignal(&a.sleep.open).Get() || a.playbackDetailsOpen
		return visibility{true, overlay, popup.Get() || ensureSignal(&a.npScrub.held).Get(), c.WindowHidden().Get()}
	}, func(state, prev visibility) {
		if !state.active {
			stop()
			if s.fullScreen {
				a.setStageFullScreen(false)
			}
			*s = stageControlState{}
			visible.Set(false)
			return
		}
		if a.win != nil {
			s.fullScreen = a.win.IsFullScreen()
		}
		s.active, s.overlay = true, state.overlay
		// 初次进入等待指针移动，关掉弹窗或结束拖动后重新计时。
		if s.wake || s.shown || state.held || prev.held || prev.overlay || state.hidden || prev.hidden {
			wake()
		}
	})
}

func (a *app) stageControlMenu(button ui.Element, build func(*ui.Menu)) ui.Element {
	// 持有展开状态才能在菜单跨出控件区域时继续显示播控，并在关闭后恢复倒计时。
	open := ui.NewSignal(false)
	p := a.pal
	edge := p.muted.Alpha(.4)
	if p.dark {
		edge = p.muted.Alpha(.25)
	}
	button = button.PopoverMenuButton(build, ui.PopoverMenuButtonOptions{Open: open,
		Panel: style.Of(style.Background(p.sidebar), style.BorderWidth(1), style.BorderColor(edge), style.LetterSpacing(-0.3))})
	ui.Watch(open.Get, func(on, was bool) {
		if on || was {
			ensureSignal(&a.controlsPopup).Set(on)
		}
	})
	return button
}

func stageControlFade(e ui.Element) ui.Element {
	return e.Style(style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}}))
}

func (a *app) stageControlLayers(tr *music.Track, art *artwork, accent style.Color, w float32) {
	c := ui.Current()
	shown := ensureSignal(&a.controlsVisible)
	// 收起后卸载控件，避免透明按钮继续接收操作或出现在无障碍树中。
	ui.Show(shown, func() {
		bg := a.stagePalette.ink.bg
		if bg.A == 0 {
			bg = style.Hex("#0b0b0d")
		}
		controlTop := a.stageControlTop()
		height := controlTop + npTabsHeight + 24
		top := stageControlFade(ui.Column().Key("stage-controls-top").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(height)).PassThrough(true))
		top.Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: bg.Alpha(.97), At: 0}, {Color: bg.Alpha(.95), At: .78}, {Color: bg.Alpha(0), At: 1},
			}}, 0)
		}).Children(func() {
			if !a.stageControls.fullScreen {
				a.npClose(shown, false)
			}
			npTabsRowAt(w, controlTop).Children(func() {
				a.paneTabs()
				a.stageStyleButton()
				a.stageLanguageButton()
				a.stageExportButton()
				a.lyricTimingButton(tr)
			})
			icon, label := iconFullScreen, T("Enter Full Screen")
			if a.stageControls.fullScreen {
				icon, label = iconExitFullScreen, T("Exit Full Screen")
			}
			left := func() float32 {
				if bar := c.TitleBar().Get(); bar.Left > 0 {
					return bar.Left + 12
				}
				return 20
			}
			iconButton(icon, 18, a.stagePalette.ink.primary, label).Key("stage-fullscreen").
				Style(style.Position(style.Absolute), style.Top(max(4, (topBar()-32)/2)), style.Left(left), style.Width(32), style.Height(32)).Tooltip(label + " (F11)").
				OnClick(a.toggleStageFullScreen)
		})
		// 播控独立浮在画面上，容器本身接收原生输入，网页不能遮住按钮间的空隙。
		stageControlFade(ui.Column().Key("stage-controls-bottom").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0))).
			Children(func() { a.stageBar(tr, art, accent) })
	})
}
