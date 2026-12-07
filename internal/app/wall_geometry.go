package app

import (
	"math"

	"mygo-music/internal/music"
)

// 封面墙的几何：一块 12×8 单元的海报拼贴，四套模板 × 四种镜像平铺成整面墙。
// 队列按块依次铺开，铺到末尾为止；格子大小各异，当前歌在其中一块里放大到
// 6×6，其余 11 张在块内让位。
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

// wallPeriod 是队列在墙上铺开的块网格：偏横向，长队列也不会变成一条竖带。
func wallPeriod(n int) (cols, rows int) {
	blocks := max(1, (n+wallSlots-1)/wallSlots)
	cols = max(1, int(ceilSqrt(float64(blocks)*2.2/1.5)))
	// 块不够铺满一行时不留空列，小队列的墙不会多出一整列空白。
	cols = min(cols, blocks)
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

// wallBlockAt 把块序号换成网格坐标：除最后一行外每行铺满，最后一行的
// 块靠右摆，墙的末尾落在右下角，滚到右下就是队列末尾。
func wallBlockAt(block, blocks, cols int) (bx, by int) {
	by = block / cols
	rowStart := by * cols
	rowBlocks := min(cols, blocks-rowStart)
	return cols - rowBlocks + (block - rowStart), by
}

// wallSameSong 判断墙上的两项是不是同一份：有效且相同的 Source+ID 就是
// 同一个条目被重复加入，Live、未知时长也照并；其余按同录音规则跨来源合并。
// sameRecording 放过 Live 和未知时长，单靠它会漏掉原样重复的条目。
func wallSameSong(a, b music.Track) bool {
	if a.Source != "" && a.ID != "" && a.Source == b.Source && a.ID == b.ID {
		return true
	}
	return sameRecording(a, b)
}

// wallVisibleOrder 是墙实际铺开的播放顺序：同一份只留一项，返回的是
// 播放顺序里的下标。当前播放的条目一定要上墙——它和更早的重复项撞上时
// 顶替更早那份的位置，镜头不会因为去重从正在播放的歌上跳走。队列本身
// 不改：续取、换批、手动插队仍按原样进队列，墙只是少画重复的那几格。
func wallVisibleOrder(queue []music.Track, order []int, at int) []int {
	vis := make([]int, 0, len(order))
	for pos, qidx := range order {
		if qidx < 0 || qidx >= len(queue) {
			continue
		}
		tr := queue[qidx]
		dup := -1
		for i, kept := range vis {
			if wallSameSong(queue[order[kept]], tr) {
				dup = i
				break
			}
		}
		if pos == at {
			if dup >= 0 {
				vis[dup] = pos
				// 同录音不传递：当前项可能同时匹配好几张已上墙的卡，替换只占了
				// 最早那份的位置；其余与当前项直接匹配的也要滤掉，否则墙上仍
				// 会留下两张互相匹配的卡。
				cur := queue[qidx]
				kept := vis[:0]
				for _, p := range vis {
					if p == pos || !wallSameSong(queue[order[p]], cur) {
						kept = append(kept, p)
					}
				}
				vis = kept
				continue
			}
			vis = append(vis, pos)
			continue
		}
		if dup >= 0 {
			continue
		}
		vis = append(vis, pos)
	}
	return vis
}

// wallSongAt 是块 (bx,by) 第 slot 位坐的墙位序号：墙只铺可见序列本身，
// 铺到末尾就留空，同一首歌不会在墙上再出现一次。序号到播放顺序的换算
// 由 wallVisibleOrder 的结果完成。
func wallSongAt(bx, by, slot, n, cols, rows int) int {
	if n <= 0 || bx < 0 || by < 0 || bx >= cols || by >= rows {
		return -1
	}
	blocks := (n + wallSlots - 1) / wallSlots
	rowStart := by * cols
	if rowStart >= blocks {
		return -1
	}
	rowBlocks := min(cols, blocks-rowStart)
	firstBX := cols - rowBlocks
	if bx < firstBX {
		return -1
	}
	k := (rowStart+bx-firstBX)*wallSlots + slot
	if k >= n {
		return -1
	}
	return k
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
