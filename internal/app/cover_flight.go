package app

import (
	"time"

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
func (a *app) startCoverFlight(c *ui.Context, img string, from, to ui.Rect) {
	if img == "" || from.W <= 0 || to.W <= 0 || a.npT > 0 || c.Preferences().ReduceMotion {
		return
	}
	a.coverFlight = &coverFlight{img: img, from: from, to: to, start: c.Now()}
}

// coverFlightView 把飞行中的封面画在页面和播放栏之上，到达后停下。
func (a *app) coverFlightView(c *ui.Context) {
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
	box := ui.Box(c.Key("cover-flight")).Absolute().Left(x).Top(y).Size(size, size).Radius(radius).Clip().
		Background(a.pal.hover)
	box.Children(func() {
		if bmp := bitmap(a.art.get(sized(f.img, 120), false)); bmp != nil {
			artImage(c, bmp, radius, 1)
		} else {
			ui.Icon(c, iconNote).Size(size*0.3, size*0.3).Center().TextColor(a.pal.faint)
		}
	})
	c.Invalidate()
}
