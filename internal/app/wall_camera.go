package app

import "math"

// 封面墙的镜头：拖动时跟手，松手按 e^(−4.2t) 滑行，点歌或切歌时用临界阻尼
// 弹簧居中。参数与 MyMusic 的 WallCamera 一致，用解析解推进，30/60/120Hz
// 算出的轨迹相同，方便无头测试按固定 dt 断言。
//
// 镜头位置是可见墙面左上角（墙面坐标），可以为负。

const (
	wallSpringOmega    = 13.0 // 临界阻尼角频率，约 0.45 秒到位
	wallSettleDistance = 0.3  // 停在目标的距离阈值，DIP
	wallSettleSpeed    = 4.0  // 停在目标的速度阈值，DIP/s
	wallFlingDecay     = 4.2  // 甩动速度衰减率，1/s
	wallFlingStopSpeed = 8.0  // 低于这个速度就停，DIP/s
	wallMaxFlingSpeed  = 3200 // 松手速度上限，DIP/s
	wallFlingMinSpeed  = 80.0 // 低于这个速度不甩，DIP/s
	wallMaxFrameDT     = 0.25 // 单帧最多推进的时间，卡顿回来不会跳很远
	wallMaxSubstep     = 0.05 // 内部子步长
)

// wallPoint 是墙面坐标里的一点。
type wallPoint struct{ X, Y float64 }

// wallFling 是一次松手后的惯性。
type wallFling struct {
	vx, vy float64 // 内容速度，镜头朝反方向走
}

// wallCamera 是墙的镜头。
// wallRide 让镜头跟着同一张卡走：队列重排把大卡挪到新格时，卡在屏幕上原地
// 不动，只有它周围的墙滑过去。cam0 是开始时的镜头位置，from 是开始时大卡的
// 左上角，都按格计，所以换格距时一起缩放。
type wallRide struct {
	cam0   wallPoint
	from   wallPoint
	bx, by int
	slot   int
}

type wallCamera struct {
	x, y   float64
	ride   *wallRide // 跟着同一张卡走；镜头一有别的运动就清掉
	vx, vy float64
	target *wallPoint
	fling  *wallFling
}

// position 是镜头此刻的位置。
func (c *wallCamera) position() wallPoint { return wallPoint{c.x, c.y} }

// resting 是镜头最终会停在哪：弹簧还在走就是弹簧终点。
func (c *wallCamera) resting() wallPoint {
	if c.target != nil {
		return *c.target
	}
	return c.position()
}

// moving 报告镜头是否还在动，界面据此决定是否继续要帧。
func (c *wallCamera) moving() bool { return c.target != nil || c.fling != nil || c.ride != nil }

// snapTo 直接跳到 p，不动画。
func (c *wallCamera) snapTo(p wallPoint) {
	c.x, c.y = p.X, p.Y
	c.vx, c.vy = 0, 0
	c.target, c.fling, c.ride = nil, nil, nil
}

// animateTo 用弹簧弹到 p；中途改目标时保留当前速度，接得上。
func (c *wallCamera) animateTo(p wallPoint) {
	c.fling, c.ride = nil, nil
	c.target = &p
}

// startRide 让镜头跟着同一张卡走，停下自己的弹簧和惯性。
func (c *wallCamera) startRide(r *wallRide) {
	c.target, c.fling = nil, nil
	c.vx, c.vy = 0, 0
	c.ride = r
}

// beginDrag 停下弹簧和惯性，返回拖动起点。
func (c *wallCamera) beginDrag() wallPoint {
	c.target, c.fling = nil, nil
	c.target, c.fling, c.ride = nil, nil, nil
	return c.position()
}

// dragTo 把镜头直接拖到 p，墙面 1:1 跟手。
func (c *wallCamera) dragTo(p wallPoint) {
	c.x, c.y = p.X, p.Y
}

// flingFrom 按松手时内容的速度开始滑行；速度不够就不甩。
// 速度超过上限时按比例缩到上限。
func (c *wallCamera) flingFrom(vx, vy float64) {
	c.target = nil
	speed := math.Hypot(vx, vy)
	if speed < wallFlingMinSpeed {
		c.fling, c.ride = nil, nil
		return
	}
	if speed > wallMaxFlingSpeed {
		k := wallMaxFlingSpeed / speed
		vx, vy = vx*k, vy*k
	}
	c.fling = &wallFling{vx, vy}
}

// clampTo 把镜头关在墙的范围内：到最后一首歌就停，不滑进空白；墙开头
// 允许回看半屏，第一张卡居中的镜头不会被拉到左上角。弹簧目标一起收，
// 到位后停稳，不会每帧被重新推出去。
func (c *wallCamera) clampTo(minX, maxX, minY, maxY float64) {
	clamp := func(v, lo, hi float64) float64 { return math.Min(math.Max(v, lo), hi) }
	if x := clamp(c.x, minX, maxX); x != c.x {
		c.x, c.vx = x, 0
		// 撞到墙边的那一轴停下，另一半的甩动继续走。
		if c.fling != nil && (x == minX && c.fling.vx > 0 || x == maxX && c.fling.vx < 0) {
			c.fling.vx = 0
		}
	}
	if y := clamp(c.y, minY, maxY); y != c.y {
		c.y, c.vy = y, 0
		if c.fling != nil && (y == minY && c.fling.vy > 0 || y == maxY && c.fling.vy < 0) {
			c.fling.vy = 0
		}
	}
	if c.fling != nil && c.fling.vx == 0 && c.fling.vy == 0 {
		c.fling = nil
	}
	if c.target != nil {
		c.target.X = clamp(c.target.X, minX, maxX)
		c.target.Y = clamp(c.target.Y, minY, maxY)
	}
}

// step 推进 dt 秒；返回这一帧镜头是否动了。
func (c *wallCamera) step(dt float64) bool {
	left := math.Min(math.Max(dt, 0), wallMaxFrameDT)
	moved := false
	for left > 1e-12 {
		h := math.Min(left, wallMaxSubstep)
		left -= h
		switch {
		case c.target != nil:
			moved = c.stepSpring(h) || moved
		case c.fling != nil:
			moved = c.stepFling(h) || moved
		default:
			return moved
		}
	}
	return moved
}

// stepSpring 是临界阻尼弹簧 x” = −ω²(x−T) − 2ωx' 的解析解：
// e(t) = (e₀ + (v₀ + ωe₀)t)·e^(−ωt)。
func (c *wallCamera) stepSpring(h float64) bool {
	t := c.target
	if t == nil {
		return false
	}
	w := wallSpringOmega
	k := math.Exp(-w * h)
	ox, oy := c.x-t.X, c.y-t.Y
	bx, by := c.vx+w*ox, c.vy+w*oy
	nx, ny := (ox+bx*h)*k, (oy+by*h)*k
	c.vx = (c.vx - w*bx*h) * k
	c.vy = (c.vy - w*by*h) * k
	c.x, c.y = t.X+nx, t.Y+ny
	if math.Abs(nx) < wallSettleDistance && math.Abs(ny) < wallSettleDistance &&
		math.Hypot(c.vx, c.vy) < wallSettleSpeed {
		c.x, c.y = t.X, t.Y
		c.target = nil
		c.vx, c.vy = 0, 0
	}
	return true
}

// stepFling 按 v(t)=v₀e^(−kt) 滑行，走到 8 DIP/s 的那一刻精确停下。
func (c *wallCamera) stepFling(h float64) bool {
	f := c.fling
	if f == nil {
		return false
	}
	speed := math.Hypot(f.vx, f.vy)
	if speed < wallFlingStopSpeed {
		c.fling = nil
		return false
	}
	untilStop := math.Log(speed/wallFlingStopSpeed) / wallFlingDecay
	hh := math.Min(h, untilStop)
	k := math.Exp(-wallFlingDecay * hh)
	travel := (1 - k) / wallFlingDecay
	c.x -= f.vx * travel
	c.y -= f.vy * travel
	f.vx *= k
	f.vy *= k
	if hh >= untilStop {
		c.fling = nil
	}
	return true
}
