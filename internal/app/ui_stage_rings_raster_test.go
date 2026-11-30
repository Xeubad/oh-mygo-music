package app

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// 在有偏移的舞台上，对照原 shader 检查软件年轮的覆盖范围：字身和髓心内部都要留空，两个源的圈都要在。
func TestRingsRasterCoverage(t *testing.T) {
	const w, h = 192, 96
	elems := []float32{50, 43, 16, 7, 122, 46, 140, 30, 140, 30, 150, 54, 150, 54, 122, 46}
	bands := []float32{15, 3, 1, 0, 0, 2, .6, .03, 13, 3, 1, 0}
	slots := []float32{1, 2, 2, 2, 4, 3, 0, -1}
	bounds := []float32{50, 43, 16, 7, 136, 42, 14, 12}
	limits := []float32{25, 22, 0, 0}
	const x0, y0, x1, y1 = 9, 8, 172, 77
	accent := ui.RGB(93, 191, 242)
	render := func(raster bool) *ui.Tester {
		var r ringsRaster
		return ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Width(w).Height(h).Background(ui.RGB(0, 0, 0)).Draw(func(p *ui.Painter, box ui.Rect) {
				if raster {
					r.draw(colorStagePaint{p: p, s: stageFrame{w: w, h: h, accent: accent}, x: box.X, y: box.Y}, x0, y0, x1, y1, 130, elems, bands, slots, bounds, limits)
					return
				}
				fx, u := ringsShader(), ringsShaderUniforms()
				v := fx.NewValues().Floats(u.elements, elems...).Floats(u.bands, bands...).Floats(u.slots, slots...).Floats(u.bounds, bounds...).Floats(u.limits, limits...).Int(u.count, 2).Float(u.fade, 130).Color(u.near, accent).Color(u.far, white).Floats(u.origin, x0, y0)
				fx.Draw(p, ui.Rect{X: box.X + x0, Y: box.Y + y0, W: x1 - x0, H: y1 - y0}, shader.Options{Values: v})
			})
		}, w, h)
	}
	a, b := render(false).Image(), render(true).Image()
	// 位图与着色器的抗锯齿采样位置可差一像素；只比较轮廓覆盖，不绑定边缘颜色。
	near := func(im *image.RGBA, x, y int) bool {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if im.RGBAAt(x+dx, y+dy).B >= 4 {
					return true
				}
			}
		}
		return false
	}
	var covered [2]int
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			ref, got := a.RGBAAt(x, y).B, b.RGBAAt(x, y).B
			if ref > 16 {
				covered[min(1, x/96)]++
			}
			if ref > 16 && !near(b, x, y) || got > 16 && !near(a, x, y) {
				t.Fatalf("(%d,%d) 年轮覆盖不同: shader=%d, software=%d", x, y, ref, got)
			}
		}
	}
	if covered[0] == 0 || covered[1] == 0 {
		t.Fatalf("应同时看到歌词和髓心的年轮，实际 %v", covered)
	}
}
