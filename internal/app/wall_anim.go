package app

import (
	"math"
	"time"
)

// 墙上的卡片按块动画：重排时一块的 12 个 slot 从当前矩形弹向新矩形。
// MyMusic 的每格 Animatable 用 spring(阻尼 0.8, 刚度 380)，这里用解析解
// 算同一条曲线，30/60/120Hz 推进结果一致，无头测试能按时间断言。
//
// 坐标是单元坐标（12×8 的格子单位），不随格距 p 变；渲染再乘 p。

const (
	wallTileStiffness = 380.0 // 刚度，质量按 1
	wallTileDamping   = 0.8   // 阻尼比
	wallTileSettle    = 0.001 // 离开目标不到这么多格、速度足够慢就算停稳
	wallTileSettleV   = 0.005
)

// wallCellF 是单元坐标里的浮点矩形，重排过渡期间使用。
type wallCellF struct{ X, Y, W, H float64 }

// wallBlock 是墙上一块的虚拟坐标，块内 12 个 slot 共用一套动画。
type wallBlock struct{ bx, by int }

// wallBlockAnim 是一块从 from 到 to 的弹簧：每个 slot 的四条边各一条。
// vel 是起点速度（格/秒），中途改目标时沿用它，位置不跳、速度不断。
type wallBlockAnim struct {
	from, to [wallSlots]wallCellF
	vel      [wallSlots][4]float64
	start    time.Time
}

// wallCellsF 把整格布局换成浮点布局。
func wallCellsF(cells [wallSlots]wallCell) [wallSlots]wallCellF {
	var out [wallSlots]wallCellF
	for i, c := range cells {
		out[i] = wallCellF{float64(c.X), float64(c.Y), float64(c.W), float64(c.H)}
	}
	return out
}

// wallTileSpring 是阻尼弹簧 x” = -k(x-T) - 2ζ√k·x' 的解析解，返回这一
// 时刻的位置和速度。ζ<1，会轻微越过目标再收住，和 MyMusic 的观感一致。
func wallTileSpring(from, to, v0, t float64) (x, v float64) {
	w := math.Sqrt(wallTileStiffness)
	zw := wallTileDamping * w
	wd := w * math.Sqrt(1-wallTileDamping*wallTileDamping)
	a := from - to
	b := (v0 + zw*a) / wd
	e := math.Exp(-zw * t)
	c, s := math.Cos(wd*t), math.Sin(wd*t)
	return to + e*(a*c+b*s), e * (v0*c - (zw*b+a*wd)*s)
}

// cells 是 now 这一刻 12 个 slot 的显示矩形。
func (an *wallBlockAnim) cells(now time.Time) (cells [wallSlots]wallCellF, vel [wallSlots][4]float64) {
	t := now.Sub(an.start).Seconds()
	if t < 0 {
		t = 0
	}
	for i := range an.from {
		f, to, v := an.from[i], an.to[i], an.vel[i]
		cells[i].X, vel[i][0] = wallTileSpring(f.X, to.X, v[0], t)
		cells[i].Y, vel[i][1] = wallTileSpring(f.Y, to.Y, v[1], t)
		cells[i].W, vel[i][2] = wallTileSpring(f.W, to.W, v[2], t)
		cells[i].H, vel[i][3] = wallTileSpring(f.H, to.H, v[3], t)
	}
	return cells, vel
}

// settled 报告这一块是否已经停稳：每一条边都贴近终点且速度足够小。
func (an *wallBlockAnim) settled(now time.Time) bool {
	cells, vel := an.cells(now)
	for i := range cells {
		if math.Abs(cells[i].X-an.to[i].X) > wallTileSettle ||
			math.Abs(cells[i].Y-an.to[i].Y) > wallTileSettle ||
			math.Abs(cells[i].W-an.to[i].W) > wallTileSettle ||
			math.Abs(cells[i].H-an.to[i].H) > wallTileSettle {
			return false
		}
		for _, v := range vel[i] {
			if math.Abs(v) > wallTileSettleV {
				return false
			}
		}
	}
	return true
}

// wallWorldF 和 wallWorld 一样把块内矩形换成墙面坐标，只是接受浮点单元，
// 过渡帧不取整，卡片连续变形。
func wallWorldF(bx, by int, c wallCellF, pitch, gap float32) wallRect {
	return wallRect{
		X: float32((float64(bx*wallBlockW) + c.X) * float64(pitch)),
		Y: float32((float64(by*wallBlockH) + c.Y) * float64(pitch)),
		W: float32(c.W*float64(pitch)) - gap,
		H: float32(c.H*float64(pitch)) - gap,
	}
}

// wallRadius 是重排过渡中的圆角：小格 12、大格 16、大卡 24（1440 档 28），
// 随格子尺寸平滑过渡，跨过三格时不突然跳一档。
func wallRadius(c wallCell, f wallCellF, grown bool, p float32) float32 {
	short := float32(min(f.W, f.H))
	if grown {
		big := float32(24)
		if float32(c.W)*p >= 520 {
			big = 28
		}
		return 16 + (big-16)*smoothstep(2, 6, short)
	}
	return 12 + 4*smoothstep(2, 3, short)
}

// cardFade 是刚展开的大卡内容的出现进度，对应 MyMusic 的 defaultEffectsSpec
// （阻尼 1、刚度 1600）：开头约 150ms 淡入并上移，落定后为 1。
func (ws *wallState) cardFade(bx, by int) float32 {
	an := ws.anims[wallBlock{bx, by}]
	if an == nil || ws.now.Before(an.start) {
		return 1
	}
	t := ws.now.Sub(an.start).Seconds()
	w := math.Sqrt(1600)
	e := math.Exp(-w * t)
	return float32(1 - e*(1+w*t))
}
