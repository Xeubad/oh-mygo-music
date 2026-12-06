package app

import "math"

// 封面墙的几何：一块 12×8 单元的海报拼贴，四套模板 × 四种镜像平铺成整面墙。
// 机制照 MyMusic 的 WallGeometry：队列按块循环铺满，格子大小各异，当前歌
// 在其中一块里放大到 6×6，其余 11 张在块内让位。
//
// 纯函数，不依赖视图，方便单测和截图外的几何校验。

const (
	wallBlockW = 12 // 一块的宽，单元
	wallBlockH = 8  // 一块的高，单元
	wallSlots  = 12 // 一块里的海报位数
	wallGrow   = 6  // 放大卡的边长，单元
)

// wallCell 是块内一个海报位，单位是单元。
type wallCell struct{ X, Y, W, H int }

// wallTemplates 是四套手画模板，已按阅读顺序（先行后列）排好，第 k 个位
// 就是队列里紧挨着的第 k 首。四套都恰好铺满 12×8，面积和 96。
var wallTemplates = [4][wallSlots]wallCell{
	{
		{0, 0, 4, 4}, {4, 0, 2, 2}, {6, 0, 3, 2}, {9, 0, 3, 4},
		{4, 2, 2, 3}, {6, 2, 3, 2}, {0, 4, 4, 2}, {6, 4, 4, 4},
		{10, 4, 2, 4}, {4, 5, 2, 3}, {0, 6, 2, 2}, {2, 6, 2, 2},
	},
	{
		{0, 0, 6, 3}, {6, 0, 2, 2}, {8, 0, 4, 3}, {6, 2, 2, 2},
		{0, 3, 2, 3}, {2, 3, 4, 3}, {8, 3, 4, 2}, {6, 4, 2, 4},
		{0, 6, 2, 2}, {2, 6, 4, 2}, {8, 5, 2, 3}, {10, 5, 2, 3},
	},
	{
		{0, 0, 3, 2}, {3, 0, 3, 2}, {6, 0, 6, 4}, {0, 2, 2, 4},
		{2, 2, 4, 4}, {6, 4, 3, 2}, {9, 4, 3, 2}, {0, 6, 2, 2},
		{2, 6, 2, 2}, {4, 6, 2, 2}, {6, 6, 3, 2}, {9, 6, 3, 2},
	},
	{
		{0, 0, 2, 4}, {2, 0, 4, 3}, {6, 0, 2, 2}, {8, 0, 4, 2},
		{6, 2, 6, 4}, {2, 3, 2, 2}, {4, 3, 2, 2}, {0, 4, 2, 4},
		{2, 5, 4, 3}, {6, 6, 2, 2}, {8, 6, 2, 2}, {10, 6, 2, 2},
	},
}

// wallFloorMod 是总为正的取模：块坐标可以为负。
func wallFloorMod(a, n int) int { return ((a % n) + n) % n }

// wallTemplateOf 按块坐标线性步进模板，相邻块总用不同模板。
func wallTemplateOf(bx, by int) int { return wallFloorMod(bx+2*by, 4) }

// wallMirrorOf 按块坐标哈希镜像，32 位无符号溢出，和参考实现逐位一致。
func wallMirrorOf(bx, by int) int {
	h := uint32(bx)*374761393 + uint32(by)*668265263
	h = (h ^ (h >> 13)) * 1274126177
	h ^= h >> 16
	return int(h % 4)
}

// wallSlotCells 是块 (bx,by) 的 12 个位：模板镜像后按阅读顺序重新排位。
// 镜像只改位置，宽高不变，封面与文字保持正向。
func wallSlotCells(bx, by int) [wallSlots]wallCell {
	t := wallTemplates[wallTemplateOf(bx, by)]
	m := wallMirrorOf(bx, by)
	var out [wallSlots]wallCell
	for i, c := range t {
		if m&1 != 0 {
			c.X = wallBlockW - c.X - c.W // 左右翻
		}
		if m&2 != 0 {
			c.Y = wallBlockH - c.Y - c.H // 上下翻
		}
		out[i] = c
	}
	// 镜像后重新按 (y, x) 排，保证第 k 个位仍是阅读顺序。
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && wallCellBefore(out[j], out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func wallCellBefore(a, b wallCell) bool {
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	return a.X < b.X
}

// wallPeriod 是队列在墙上循环的块周期：偏横向，长队列也不会变成一条竖带。
func wallPeriod(n int) (cols, rows int) {
	blocks := max(1, (n+wallSlots-1)/wallSlots)
	cols = max(1, int(ceilSqrt(float64(blocks)*2.2/1.5)))
	rows = max(1, (blocks+cols-1)/cols)
	return cols, rows
}

// ceilSqrt 是向上取整的平方根。
func ceilSqrt(v float64) float64 {
	if v <= 0 {
		return 0
	}
	return math.Ceil(math.Sqrt(v))
}

// wallSongAt 是块 (bx,by) 第 slot 位坐的队列下标，队列在周期里循环。
func wallSongAt(bx, by, slot, n, cols, rows int) int {
	if n <= 0 {
		return -1
	}
	k := (wallFloorMod(by, rows)*cols+wallFloorMod(bx, cols))*wallSlots + slot
	return k % n
}

// wallWorld 把一个块内矩形换成墙面坐标：左上角对齐单元线，宽高各扣一道缝。
func wallWorld(bx, by int, c wallCell, pitch, gap float32) wallRect {
	return wallRect{
		X: (float32(bx*wallBlockW + c.X)) * pitch,
		Y: (float32(by*wallBlockH + c.Y)) * pitch,
		W: float32(c.W)*pitch - gap,
		H: float32(c.H)*pitch - gap,
	}
}

// uiRect 是墙面上的矩形，和 ui.Rect 同构，但几何层不依赖视图包。
type uiRect struct{ X, Y, W, H float32 }

func (r uiRect) right() float32   { return r.X + r.W }
func (r uiRect) bottom() float32  { return r.Y + r.H }
func (r uiRect) centerX() float32 { return r.X + r.W/2 }
func (r uiRect) centerY() float32 { return r.Y + r.H/2 }
