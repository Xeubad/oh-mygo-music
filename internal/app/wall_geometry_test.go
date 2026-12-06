package app

import "testing"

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

// 300 首的墙铺 7×4 块，负块坐标也映射到真实队列下标。
func TestWallQueueMapping(t *testing.T) {
	cols, rows := wallPeriod(300)
	if cols != 7 || rows != 4 {
		t.Fatalf("300 songs tile %d×%d blocks, want 7×4", cols, rows)
	}
	// spec 的样例：(−1,−1)/10 是显示第 35 首，即下标 34。
	if got := wallSongAt(-1, -1, 10, 300, cols, rows); got != 34 {
		t.Errorf("block (-1,-1) slot 10 is song %d, want 34", got)
	}
	for n := 1; n <= 40; n++ {
		c, r := wallPeriod(n)
		for bx := -3; bx <= 3; bx++ {
			for by := -3; by <= 3; by++ {
				for s := range wallSlots {
					if got := wallSongAt(bx, by, s, n, c, r); got < 0 || got >= n {
						t.Fatalf("n=%d block (%d,%d) slot %d is song %d", n, bx, by, s, got)
					}
				}
			}
		}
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
