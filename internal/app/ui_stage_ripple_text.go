package app

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// 水印和字后柔光共用白色遮罩，换封面只需改着色。前景仍画整行塑形的原分辨率字簇。
type waveMask struct {
	shape                  *ui.TextLayout
	canvas                 *ui.Canvas
	pad, w, h, scale, face float32
}

func newWaveMask(text string, font ui.Font, width, blur, face, halo float32) *waveMask {
	k := min(1, max(.25, 16/font.Size)) // 小字号不再缩小，柔光最多只取原长宽的四分之一
	font.Size *= k
	shape := ui.ShapeRichText([]ui.Span{{Text: text, Shadow: ui.NewTextShadow(0, 0, blur*k, white.Alpha(halo))}}, font, width*k)
	w, h := shape.Size()
	pad := float32(math.Ceil(float64(1.5*blur*k))) + 1 // 模糊在三个标准差处才透明
	return &waveMask{shape: shape, pad: pad, w: w / k, h: h / k, scale: k, face: face}
}

func (m *waveMask) draw(p *ui.Painter, x, y, zoom float32, tint ui.Color) {
	if tint.A == 0 {
		return
	}
	if m.canvas == nil {
		// MyGo 仅可靠保留本帧实际显示的 Canvas；预热时只塑形，第一次显示时再生成遮罩，避免水印缺字。
		cw, ch := int(math.Ceil(float64(m.w*m.scale+2*m.pad))), int(math.Ceil(float64(m.h*m.scale+2*m.pad)))
		m.canvas = ui.NewCanvas(cw, ch)
		m.canvas.Draw(p, func(cp *ui.Painter) {
			// 完全透明的前景会让 MyGo 连阴影也略过。纯阴影时用一个色阶的前景。
			cp.TextLayout(m.shape, m.pad, m.pad, white.Alpha(max(1./255, m.face)))
		})
		m.shape = nil
	}
	cw, ch := m.canvas.Size()
	k := zoom / m.scale
	p.ImageRegion(m.canvas.Bitmap(), ui.Rect{}, ui.Rect{X: x - m.pad*k, Y: y - m.pad*k, W: float32(cw) * k, H: float32(ch) * k}, ui.ImageOptions{Tint: tint})
}

func (d colorStagePaint) waveWatermarkMask(l *colorStageLayout) *waveMask {
	if l.watermark != nil {
		return l.watermark
	}
	word, font := d.waveWatermarkFont(l)
	if word == "" {
		return nil
	}
	l.watermark = newWaveMask(word, font, d.s.w, max(8, d.s.h*.02), .88*.3, .3*.3)
	return l.watermark
}

func (d colorStagePaint) waveWatermarkFont(l *colorStageLayout) (string, ui.Font) {
	word := rippleKeyword(l.line, strings.TrimSpace(l.line.Text))
	if word == "" {
		return "", ui.Font{}
	}
	w, h := d.s.w, d.s.h
	font := ui.Font{Size: max(28, min(h*.34, w*.8/float32(utf8.RuneCountInString(word)))) * .8, Weight: 800}
	if sw, _ := ui.ShapeText(word, font, w).Size(); sw > w*.96 {
		font.Size *= w * .96 / sw
	}
	return word, font
}

func (d colorStagePaint) waveTokenMask(l *colorStageLayout, g *colorStagePiece) *waveMask {
	if g.waveGlow == nil {
		g.waveGlow = newWaveMask(g.text, l.textFont, 0, max(10, d.s.h*.03), 0, .5)
	}
	return g.waveGlow
}
