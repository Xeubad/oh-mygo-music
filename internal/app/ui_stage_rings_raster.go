package app

import (
	"image"
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/egoist/mygo/ui"
)

// 软件后端逐像素解释 ringsFragment 会比光栅化本身慢一个数量级。
// 共享 GPU 的轮廓、圈线和裁剪参数，只把这个透明层画入可复用的位图；字和辉光不降采样。
type ringsRaster struct {
	pixels        *image.RGBA
	bitmap        *ui.Bitmap
	fields        [ringsMaxSlots]*ringsField
	width, height float32
}

// 同一歌词（或间奏髓心）的距离、木纹扭曲和距离衰减都不随播放进度变化。
// 只缓存屏幕上实际用过的采样点，避免换句那一帧就光栅整个窗口。
type ringsField struct {
	elems       []float32
	gap, corner float32
	points      []ringsPoint
}
type ringsPoint struct{ dist, fade float32 }

func (r *ringsRaster) draw(d colorStagePaint, x0, y0, x1, y1, fade float32, elems, bands, slots, bounds, limits []float32) {
	// 年轮最细的半线宽是 0.5 个手机 dp，按 360dp 逻辑宽度至少保留一对采样点。
	scale := min(d.p.Scale(), 720/max(d.s.w, d.s.h))
	w, h := int(math.Ceil(float64(d.s.w*scale))), int(math.Ceil(float64(d.s.h*scale)))
	if r.width != d.s.w || r.height != d.s.h || r.pixels == nil || r.pixels.Rect.Dx() != w || r.pixels.Rect.Dy() != h {
		r.pixels = image.NewRGBA(image.Rect(0, 0, w, h))
		r.bitmap = ui.NewBitmap(r.pixels)
		r.fields = [ringsMaxSlots]*ringsField{}
		r.width, r.height = d.s.w, d.s.h
	}
	sx, sy := float32(w)/d.s.w, float32(h)/d.s.h
	left, top := int(math.Floor(float64(x0*sx))), int(math.Floor(float64(y0*sy)))
	right, bottom := min(w, int(math.Ceil(float64(x1*sx)))), min(h, int(math.Ceil(float64(y1*sy))))
	if right <= left || bottom <= top {
		return
	}
	// 匹配形状而非槽位编号：新句排在最前面，上一句剩下的外圈仍可复用原距离场。
	prev := r.fields
	var fields [ringsMaxSlots]*ringsField
	matched := [ringsMaxSlots]bool{}
	for i, begin := 0, 0; i < len(slots); i += 4 {
		end := int(slots[i]) * 4
		for j, f := range prev {
			if !matched[j] && f != nil && f.gap == slots[i+2] && f.corner == slots[i+3] && slices.Equal(f.elems, elems[begin:end]) {
				fields[i/4] = f
				matched[j] = true
				break
			}
		}
		begin = end
	}
	for i, begin := 0, 0; i < len(slots); i += 4 {
		end := int(slots[i]) * 4
		if fields[i/4] == nil {
			f := &ringsField{}
			for j, old := range prev {
				if !matched[j] && old != nil {
					f = old
					matched[j] = true
					break
				}
			}
			if f.points == nil {
				f.points = make([]ringsPoint, w*h)
			} else {
				clear(f.points)
			}
			f.elems = append(f.elems[:0], elems[begin:end]...)
			f.corner, f.gap = slots[i+3], slots[i+2]
			fields[i/4] = f
		}
		begin = end
	}
	r.fields = fields
	// 多个光栅线程各写自己的行，全部完成后才把位图交给主线程；小预览避免调度开销。
	n := min(8, runtime.GOMAXPROCS(0), 1+(right-left)*(bottom-top)/8192)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		yStart, yEnd := top+i*(bottom-top)/n, top+(i+1)*(bottom-top)/n
		rows := func() {
			for y := yStart; y < yEnd; y++ {
				row := r.pixels.Pix[y*r.pixels.Stride+left*4 : y*r.pixels.Stride+right*4]
				clear(row)
				for x := left; x < right; x++ {
					px, py := (float32(x)+.5)/sx, (float32(y)+.5)/sy
					nearest, total := float32(20000), float32(0)
					firstB := 0
					for i := 0; i < len(slots); i += 4 {
						endB := int(slots[i+1]) * 4
						f := fields[i/4]
						if ringsBoxDist(px, py, bounds[i:i+4], 0) <= limits[i/4] {
							point := &f.points[y*w+x]
							if point.fade == 0 {
								*point = f.sample(px, py, fade)
							}
							if point.fade > 0 {
								nearest = min(nearest, point.dist)
								total += point.fade * ringsBandAmount(point.dist, bands[firstB:endB])
							}
						}
						firstB = endB
					}
					if total <= 0 {
						continue
					}
					a := float32(1-math.Exp(-1.6*float64(total))) * ringsOpacity
					t := clamp01(nearest / fade * 1.6)
					pix := row[(x-left)*4:][:4]
					channel := func(v uint8) uint8 { return uint8(lerp(float32(v), 255, t)*a + .5) }
					pix[0], pix[1], pix[2], pix[3] = channel(d.s.accent.R), channel(d.s.accent.G), channel(d.s.accent.B), uint8(255*a+.5)
				}
			}
		}
		if i == n-1 {
			rows()
		} else {
			wg.Go(rows)
		}
	}
	wg.Wait()
	r.bitmap.Update(r.pixels)
	src := ui.Rect{X: float32(left), Y: float32(top), W: float32(right - left), H: float32(bottom - top)}
	d.p.ImageRegion(r.bitmap, src, ui.Rect{X: d.x + src.X/sx, Y: d.y + src.Y/sy, W: src.W / sx, H: src.H / sy}, ui.ImageOptions{})
}

func (f *ringsField) sample(x, y, fade float32) ringsPoint {
	raw := ringsDistance(x, y, f.elems, f.corner) - f.gap
	if raw > 0 {
		gx, gy := x/260, y/260
		grain := (ringsNoise(gx, gy)*.7 + ringsNoise(gx*2.3+7.1, gy*2.3+7.1)*.3 - .5) * .22
		d := raw + grain*min(raw, 600)
		if d < fade {
			return ringsPoint{d, float32(math.Pow(float64(1-d/fade), 1.8)) * ringsSmooth(raw/24)}
		}
	}
	// 零表示尚未计算，负值表示已计算且永远不着色。
	return ringsPoint{fade: -1}
}

func ringsBandAmount(d float32, bands []float32) float32 {
	var amount, last float32
	for i := 0; i < len(bands); i += 4 {
		b := bands[i : i+4]
		edge := (abs32(d-b[0]) - b[1]) / 1.2
		if edge < 1 {
			amount += (1 - ringsSmooth(edge)) * b[2]
		}
		if d >= b[0] && d < last {
			amount += b[3]
		}
		last = b[0]
	}
	return amount
}

func ringsSmooth(x float32) float32 { x = clamp01(x); return x * x * (3 - 2*x) }

func ringsNoise(x, y float32) float32 {
	i, j := float32(math.Floor(float64(x))), float32(math.Floor(float64(y)))
	u, v := ringsSmooth(x-i), ringsSmooth(y-j)
	jitter := func(a, b float32) float32 {
		n := float32(math.Sin(float64(a*127.1+b*311.7))) * 43758.5453
		return n - float32(math.Floor(float64(n)))
	}
	return lerp(lerp(jitter(i, j), jitter(i+1, j), u), lerp(jitter(i, j+1), jitter(i+1, j+1), u), v)
}

func ringsBoxDist(x, y float32, b []float32, corner float32) float32 {
	r := min(corner, b[2], b[3])
	dx, dy := abs32(x-b[0])-b[2]+r, abs32(y-b[1])-b[3]+r
	if dx <= 0 || dy <= 0 {
		return max(dx, dy) - r
	}
	return float32(math.Sqrt(float64(dx*dx+dy*dy))) - r
}

func ringsDistance(x, y float32, elems []float32, corner float32) float32 {
	best := float32(20000)
	if corner >= 0 {
		for i := 0; i < len(elems); i += 4 {
			best = min(best, ringsBoxDist(x, y, elems[i:i+4], corner))
		}
		return best
	}
	// 间奏髓心是闭合多边形，按射线奇偶去掉内部，不能只到外接框算距离。
	inside := false
	for i := 0; i < len(elems); i += 4 {
		e := elems[i : i+4]
		dx, dy := e[2]-e[0], e[3]-e[1]
		qx, qy := x-e[0], y-e[1]
		t := clamp01((qx*dx + qy*dy) / max(dx*dx+dy*dy, .0001))
		rx, ry := qx-t*dx, qy-t*dy
		best = min(best, float32(math.Sqrt(float64(rx*rx+ry*ry))))
		if (e[1] > y) != (e[3] > y) && x < e[0]+dx*qy/dy {
			inside = !inside
		}
	}
	if inside {
		return -1
	}
	return best
}
