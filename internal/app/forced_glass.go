package app

// 本文件的胶囊材质只在播放器内部使用，不修改 Windows 的全局透明设置。
// 不用 glass.Glass/Blur：它们读系统透明开关会画成实底。
// 直接用半透明填充 + 高光边，和队列面板的 Background 一样，真实窗口必然透。

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// forcedGlass 是半透明 + 高光边的胶囊材质，带按压生长与悬停亮边反馈。
type forcedGlass struct {
	interactive bool
	// dark 固定用暗底，给浮在深色封面上的顶部按钮用，避免浅色底发白。
	dark bool
}

// 材质按按钮保留进度，直接读绘制状态，避免覆盖按钮给文字变色绑定的 OnHover。
type forcedGlassState struct {
	forcedGlass
	grow, hover glassTween
}

func (g forcedGlass) AttachMaterial(ui.Element) ui.Material {
	if !g.interactive {
		return g
	}
	return &forcedGlassState{forcedGlass: g}
}

type glassTween struct {
	from, value, target float32
	start               time.Time
}

func (v *glassTween) step(p *ui.Painter, active bool, duration time.Duration) float32 {
	now := p.Now()
	if target := b2f(active); target != v.target {
		v.from, v.target, v.start = v.value, target, now
	}
	elapsed := now.Sub(v.start)
	if p.Preferences().ReduceMotion || elapsed >= duration {
		v.value = v.target
	} else if v.value != v.target {
		v.value = lerp(v.from, v.target, ui.EaseOut(float32(elapsed)/float32(duration)))
		p.RepaintNext()
	}
	return v.value
}

func (g forcedGlass) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	g.paint(p, box, radii, 0)
}

func (g *forcedGlassState) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	grow := g.grow.step(p, p.Pressed(), 150*time.Millisecond)
	hover := g.hover.step(p, p.Hovered(), 120*time.Millisecond)
	dx, dy := 1.1*grow, 0.45*grow
	box = ui.Rect{X: box.X - dx, Y: box.Y - dy, W: box.W + 2*dx, H: box.H + 2*dy}
	for i := range radii {
		if radii[i] > 0 {
			radii[i] += dy
		}
	}
	g.forcedGlass.paint(p, box, radii, hover)
}

// paint 画半透明填充与高光边，透出背后的封面；hover 越高，底和边越亮。
func (g forcedGlass) paint(p *ui.Painter, box ui.Rect, radii [4]float32, hover float32) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	bg, edge := s.Hex("#ffffff").Alpha(0.42), s.Hex("#ffffff").Alpha(0.32)
	if p.Theme().Dark {
		bg, edge = s.Hex("#ffffff").Alpha(0.16), s.Hex("#ffffff").Alpha(0.22)
	}
	if g.dark {
		bg, edge = s.Hex("#0b0b0d").Alpha(0.42), s.Hex("#ffffff").Alpha(0.16)
	}
	if hover > 0 {
		bg = bg.Mix(white, 0.22*hover)
		edge = edge.Mix(white, 0.5*hover)
	}
	if p.Preferences().HighContrast {
		bg = p.Theme().Surface
	}
	p.FillRadii(box, radii, bg)
	p.Border(box, edge, 1, max(radii[0], radii[1], radii[2], radii[3]))
}
