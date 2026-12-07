package app

import (
	"slices"
	"testing"

	"mygo-music/internal/music"
)

// 每套模板和它的四种镜像都恰好铺满 12×8：12 个位、面积 96、不重叠。
func TestWallTemplatesCoverBlock(t *testing.T) {
	for ti, tmpl := range wallTemplates {
		for m := range 4 {
			cells := make([]wallCell, wallSlots)
			for i, c := range tmpl {
				if m&1 != 0 {
					c.X = wallBlockW - c.X - c.W
				}
				if m&2 != 0 {
					c.Y = wallBlockH - c.Y - c.H
				}
				cells[i] = c
			}
			area := 0
			grid := make([][]bool, wallBlockH)
			for y := range grid {
				grid[y] = make([]bool, wallBlockW)
			}
			for _, c := range cells {
				area += c.W * c.H
				if c.X < 0 || c.Y < 0 || c.X+c.W > wallBlockW || c.Y+c.H > wallBlockH {
					t.Fatalf("template %d mirror %d: %v is outside the block", ti, m, c)
				}
				for y := c.Y; y < c.Y+c.H; y++ {
					for x := c.X; x < c.X+c.W; x++ {
						if grid[y][x] {
							t.Fatalf("template %d mirror %d: %v overlaps", ti, m, c)
						}
						grid[y][x] = true
					}
				}
			}
			if area != wallBlockW*wallBlockH {
				t.Fatalf("template %d mirror %d covers %d cells", ti, m, area)
			}
		}
	}
}

// 192 种放大重排各含一个 6×6，其余 11 张铺满剩下的 60 格，不重叠。
func TestWallReflowCoversBlock(t *testing.T) {
	for ti := range 4 {
		for m := range 4 {
			for slot := range wallSlots {
				cells := wallReflowCells(ti, m, slot)
				area := 0
				grown := 0
				grid := make([][]bool, wallBlockH)
				for y := range grid {
					grid[y] = make([]bool, wallBlockW)
				}
				for i, c := range cells {
					area += c.W * c.H
					if i == slot {
						if c.W != wallGrow || c.H != wallGrow {
							t.Fatalf("t%d m%d s%d: the grown cover is %v", ti, m, slot, c)
						}
					}
					if c.X < 0 || c.Y < 0 || c.X+c.W > wallBlockW || c.Y+c.H > wallBlockH {
						t.Fatalf("t%d m%d s%d: %v is outside", ti, m, slot, c)
					}
					for y := c.Y; y < c.Y+c.H; y++ {
						for x := c.X; x < c.X+c.W; x++ {
							if grid[y][x] {
								t.Fatalf("t%d m%d s%d: %v overlaps", ti, m, slot, c)
							}
							grid[y][x] = true
						}
					}
					if c.W == wallGrow && c.H == wallGrow {
						grown++
					}
				}
				if area != wallBlockW*wallBlockH || grown != 1 {
					t.Fatalf("t%d m%d s%d: area %d, %d grown", ti, m, slot, area, grown)
				}
			}
		}
	}
}

// 墙只铺队列本身：每首歌只出现一次，队列铺完就留空，不再从头循环。
func TestWallQueueMapping(t *testing.T) {
	for n := 1; n <= 40; n++ {
		c, r := wallPeriod(n)
		seen := map[int]int{}
		for bx := -3; bx <= 3; bx++ {
			for by := -3; by <= 3; by++ {
				for s := range wallSlots {
					got := wallSongAt(bx, by, s, n, c, r)
					if got < 0 {
						continue
					}
					if got >= n {
						t.Fatalf("n=%d block (%d,%d) slot %d is song %d", n, bx, by, s, got)
					}
					seen[got]++
				}
			}
		}
		if len(seen) != n {
			t.Fatalf("n=%d: the wall shows %d songs, want %d", n, len(seen), n)
		}
		for song, count := range seen {
			if count != 1 {
				t.Fatalf("n=%d: song %d is on the wall %d times", n, song, count)
			}
		}
	}
	// 300 首铺 7×4 块，按行的阅读顺序线性排：(1,0) 是第 13 首。
	cols, rows := wallPeriod(300)
	if cols != 7 || rows != 4 {
		t.Fatalf("300 songs tile %d×%d blocks, want 7×4", cols, rows)
	}
	if got := wallSongAt(1, 0, 0, 300, cols, rows); got != 12 {
		t.Errorf("block (1,0) slot 0 is song %d, want 12", got)
	}
	if got := wallSongAt(0, 1, 0, 300, cols, rows); got != 84 {
		t.Errorf("block (0,1) slot 0 is song %d, want 84", got)
	}
	// 墙外和队列末尾之后都没有歌。
	if got := wallSongAt(-1, 0, 0, 300, cols, rows); got != -1 {
		t.Errorf("a block left of the wall is song %d, want none", got)
	}
	if got := wallSongAt(0, 0, 5, 3, 1, 1); got != -1 {
		t.Errorf("slot 5 of a 3-song wall is song %d, want none", got)
	}
}

// 最后一行靠右摆：末尾那首歌落在墙的右下角，滚到右下就是队列末尾。
func TestWallEndsAtTheBottomRight(t *testing.T) {
	for _, n := range []int{1, 7, 13, 40, 48, 100, 300} {
		cols, rows := wallPeriod(n)
		blocks := (n + wallSlots - 1) / wallSlots
		bx, by := wallBlockAt(blocks-1, blocks, cols)
		if bx != cols-1 || by != rows-1 {
			t.Errorf("n=%d: the last block is (%d,%d), want the bottom right (%d,%d)", n, bx, by, cols-1, rows-1)
		}
		pos := -1
		for s := range wallSlots {
			if got := wallSongAt(bx, by, s, n, cols, rows); got > pos {
				pos = got
			}
		}
		if pos != n-1 {
			t.Errorf("n=%d: the last song %d sits at slot %d", n, n-1, pos)
		}
	}
}

// 墙只画同一段录音的一份；Live 等不同版本各留一份；正在播的那份顶替更早的重复项。
func TestWallVisibleOrder(t *testing.T) {
	queue := []music.Track{
		song("a1", "同一首", "歌手"),
		song("b1", "另一首", "歌手"),
		song("a2", "同一首", "歌手"),
		song("c1", "同一首（Live）", "歌手"),
		song("a3", "同一首", "歌手"),
	}
	order := []int{0, 1, 2, 3, 4}
	if got := wallVisibleOrder(queue, order, 0); !slices.Equal(got, []int{0, 1, 3}) {
		t.Errorf("wall order = %v, want the recording once: [0 1 3]", got)
	}
	// 播到第二份时它顶替第一份的位置，不把当前歌挪到墙末尾。
	if got := wallVisibleOrder(queue, order, 2); !slices.Equal(got, []int{2, 1, 3}) {
		t.Errorf("wall order with the second copy playing = %v, want [2 1 3]", got)
	}
}

// 同源同 ID 就是同一份，Live、零时长也照并；不同 ID 的现场版与录音室版分开；
// 空 ID 不按身份误并，仍交给同录音规则判断。
func TestWallVisibleOrderSameIdentity(t *testing.T) {
	live := song("live", "同一首（Live）", "歌手")
	live.Source = "fake"
	zero := song("zero", "未知时长", "歌手")
	zero.Source, zero.Duration = "fake", 0
	studio := song("studio", "同一首", "歌手")
	studio.Source = "fake"
	hall := song("hall", "同一首（Live）", "歌手")
	hall.Source, hall.Duration = "fake", 191000
	empty1 := song("", "空身份（Live）", "歌手")
	empty1.Source = "fake"
	empty2 := song("", "另一空身份（Live）", "歌手")
	empty2.Source = "fake"
	queue := []music.Track{live, live, zero, zero, studio, hall, empty1, empty2}
	order := []int{0, 1, 2, 3, 4, 5, 6, 7}
	if got := wallVisibleOrder(queue, order, 0); !slices.Equal(got, []int{0, 2, 4, 5, 6, 7}) {
		t.Errorf("wall order = %v, want [0 2 4 5 6 7]", got)
	}
}

// 当前项可能同时匹配多张已上墙的卡：替换最早那份后，其余直接匹配的也要滤掉。
func TestWallVisibleOrderCurrentReplacesAllMatches(t *testing.T) {
	first := song("a", "同一首", "歌手")
	first.Source, first.Duration = "fake", 180000
	second := song("b", "同一首", "歌手")
	second.Source, second.Duration = "fake", 190000
	third := song("c", "同一首", "歌手")
	third.Source, third.Duration = "fake", 185000
	queue := []music.Track{first, second, third}
	order := []int{0, 1, 2}
	if got := wallVisibleOrder(queue, order, 2); !slices.Equal(got, []int{2}) {
		t.Errorf("wall order = %v, want [2]", got)
	}
}

// 世界坐标对齐单元线，并扣掉一道缝：1200 档的 6×6 大卡是 472。
func TestWallWorldRect(t *testing.T) {
	const p, g = 80, 8
	r := wallWorld(0, 0, wallCell{0, 0, 6, 6}, p, g)
	if r.W != 472 || r.H != 472 {
		t.Fatalf("a 6×6 cover is %v×%v, want 472×472", r.W, r.H)
	}
	second := wallWorld(1, 0, wallCell{0, 0, 2, 2}, p, g)
	if second.X != 12*p || second.W != 152 {
		t.Errorf("the next block starts at %v with a %v wide cover", second.X, second.W)
	}
}

// 镜像与模板按块坐标变化，相邻块不会一直用同一套。
func TestWallBlockVariety(t *testing.T) {
	seen := map[[2]int]bool{}
	for bx := -2; bx <= 2; bx++ {
		for by := -2; by <= 2; by++ {
			seen[[2]int{wallTemplateOf(bx, by), wallMirrorOf(bx, by)}] = true
		}
	}
	if len(seen) < 8 {
		t.Errorf("a 5×5 patch uses only %d template/mirror pairs: %v", len(seen), seen)
	}
	// spec 2.2 的块表：块坐标决定模板和镜像。
	for _, c := range []struct {
		bx, by, tmpl, mirror int
	}{{0, 0, 0, 0}, {-1, 0, 3, 1}, {1, 0, 1, 2}, {2, 0, 2, 1}} {
		if got := wallTemplateOf(c.bx, c.by); got != c.tmpl {
			t.Errorf("block (%d,%d) uses template %d, want %d", c.bx, c.by, got, c.tmpl)
		}
		if got := wallMirrorOf(c.bx, c.by); got != c.mirror {
			t.Errorf("block (%d,%d) uses mirror %d, want %d", c.bx, c.by, got, c.mirror)
		}
	}
}
