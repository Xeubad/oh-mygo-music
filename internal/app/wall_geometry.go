package app

import "mygo-music/internal/music"

// 封面墙的几何：一块 12×8 单元的海报拼贴，四套模板 × 四种镜像平铺成整面墙。
// 格子大小各异，当前歌在其中一块里放大到 6×6，其余 11 张在块内让位。
//
// 哪一首先坐哪个格子不在这里定：落位是墙的状态（ui_wall.go 的 wallState），
// 新歌跟着视野走，所以本文件只剩下与状态无关的模板、镜像和世界坐标换算。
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

// abs 是整数的绝对值。
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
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
