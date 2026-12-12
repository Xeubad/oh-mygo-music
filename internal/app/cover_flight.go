package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const coverFlightTime = 280 * time.Millisecond

// coverFlight 是一张从列表行飞向播放栏的封面。
type coverFlight struct {
	img   string
	from  ui.Rect
	to    ui.Rect
	start time.Time
}

// startCoverFlight 记下一次封面转场；播放栏当前不可见时不飞。
func (a *app) startCoverFlight(img string, from, to ui.Rect) {
	c := ui.Current()
	if img == "" || from.W <= 0 || to.W <= 0 || a.npT.Peek() > 0 || c.Preferences().ReduceMotion {
		return
	}
	a.coverFlight = &coverFlight{img: img, from: from, to: to, start: c.Now()}
	bump(a.coverFlightTick)
}

// coverFlightView 把飞行中的封面画在页面和播放栏之上，到达后停下。
func (a *app) coverFlightView() {
	tick := ensureSignal(&a.coverFlightTick)
	ui.Dynamic(func() { tick.Get(); a.coverFlightFrame(tick) })
}

func (a *app) coverFlightFrame(tick *ui.Signal[int]) {
	c := ui.Current()
	f := a.coverFlight
	if f == nil {
		return
	}
	k := clamp01(float32(c.Now().Sub(f.start)) / float32(coverFlightTime))
	if k >= 1 {
		a.coverFlight = nil
		return
	}
	e := wallEaseOut(k)
	x, y := lerp(f.from.X, f.to.X, e), lerp(f.from.Y, f.to.Y, e)
	size := lerp(f.from.W, f.to.W, e)
	radius := lerp(6, npFromRadius, e)
	box := ui.Box().Key("cover-flight").Style(s.Position(s.Absolute), s.Left(x), s.Top(y), s.Width(size), s.Height(size), s.Radius(radius), s.Overflow(s.Clip), s.Background(a.pal.hover))
	box.Children(func() {
		bmp := ui.NewMemo(func() *ui.Bitmap { return bitmap(a.art.watch(sized(f.img, 120), false)) })
		artImage(bmp.Get, radius, nil)
		ui.Show(func() bool { return bmp.Get() == nil }, func() {
			ui.Icon(iconNote).Style(s.Width(size*0.3), s.Height(size*0.3), s.Align(s.Center), s.Justify(s.Center), s.TextColor(a.pal.faint))
		})
	})
	scheduleIn(tick, 16*time.Millisecond)
}
