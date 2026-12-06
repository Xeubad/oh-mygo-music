package app

import (
	"math"
	"testing"
)

// 以 2400 DIP/s 甩出，滑行约 569.5 DIP、约 1.36 秒停下，且 30/60/120Hz 结果一致。
func TestWallFlingTravelsTheSameAtAnyFrameRate(t *testing.T) {
	ends := map[float64]wallPoint{}
	for _, hz := range []float64{30, 60, 120} {
		var c wallCamera
		c.flingFrom(2400, 0)
		dt := 1 / hz
		for range int(3 * hz) {
			c.step(dt)
		}
		ends[hz] = c.position()
	}
	base := ends[60]
	if math.Abs(base.X+569.524) > 0.5 {
		t.Errorf("2400 DIP/s travelled %v, want about -569.5", base.X)
	}
	for hz, p := range ends {
		if math.Abs(p.X-base.X) > 0.5 || math.Abs(p.Y-base.Y) > 0.5 {
			t.Errorf("%vHz ended at %v, 60Hz at %v", hz, p, base)
		}
	}
	// 停下来后不再请求帧。
	var c wallCamera
	c.flingFrom(2400, 0)
	for range 300 {
		c.step(1.0 / 60)
	}
	if c.moving() {
		t.Error("a thrown wall kept asking for frames after it stopped")
	}
}

// 弹簧把镜头送到目标：0.45 秒走完 98%，0.9 秒内停稳，误差不超过 0.3 DIP。
func TestWallSpringSettles(t *testing.T) {
	var c wallCamera
	c.animateTo(wallPoint{1200, -400})
	for range 27 { // 0.45s at 60Hz
		c.step(1.0 / 60)
	}
	if got := c.position(); math.Abs(got.X-1200) > 24 || math.Abs(got.Y+400) > 24 {
		t.Errorf("after 0.45s the camera is at %v", got)
	}
	for range 40 { // 到 1.1s
		c.step(1.0 / 60)
	}
	got := c.position()
	if math.Abs(got.X-1200) > 0.3 || math.Abs(got.Y+400) > 0.3 || c.moving() {
		t.Errorf("the camera did not settle: %v, moving %v", got, c.moving())
	}
}

// 中途改目标保留速度，位置不跳。
func TestWallSpringRetargetsWithoutJump(t *testing.T) {
	var c wallCamera
	c.animateTo(wallPoint{1000, 0})
	for range 10 {
		c.step(1.0 / 60)
	}
	before := c.position()
	c.animateTo(wallPoint{-1000, 0})
	after := c.position()
	if math.Abs(after.X-before.X) > 1e-9 || math.Abs(after.Y-before.Y) > 1e-9 {
		t.Errorf("retargeting jumped from %v to %v", before, after)
	}
	for range 120 {
		c.step(1.0 / 60)
	}
	if got := c.position(); math.Abs(got.X+1000) > 0.3 {
		t.Errorf("the camera ended at %v, want -1000", got)
	}
}

// 拖动立刻接管：弹簧和惯性都停，松手速度不继承。
func TestWallDragTakesOver(t *testing.T) {
	var c wallCamera
	c.animateTo(wallPoint{1000, 0})
	c.step(1.0 / 60)
	c.beginDrag()
	c.dragTo(wallPoint{10, 20})
	for range 10 {
		c.step(1.0 / 60)
	}
	if got := c.position(); got.X != 10 || got.Y != 20 {
		t.Errorf("the camera drifted to %v after a drag", got)
	}
	// 低速松手不甩。
	c.flingFrom(50, 0)
	for range 10 {
		c.step(1.0 / 60)
	}
	if got := c.position(); got.X != 10 {
		t.Errorf("a slow release flung the wall to %v", got)
	}
}
