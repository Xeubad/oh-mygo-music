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

// 墙按方环铺开：每块 12 位各坐一首，既不漏格也不重复；墙位序号和块坐标
// 互为反函数，铺到哪一圈都能算回来。
func TestWallCellsTileTheRings(t *testing.T) {
	seen := map[int]bool{}
	for bx := -3; bx <= 3; bx++ {
		for by := -3; by <= 3; by++ {
			for s := range wallSlots {
				k := wallSlotIndex(bx, by, s)
				if gbx, gby, gs := wallCellOf(k); gbx != bx || gby != by || gs != s {
					t.Fatalf("block (%d,%d) slot %d is wall cell %d, which maps back to (%d,%d,%d)", bx, by, s, k, gbx, gby, gs)
				}
				if seen[k] {
					t.Fatalf("wall cell %d is used twice", k)
				}
				seen[k] = true
			}
		}
	}
	// 7×7 块正好是第 0 到第 3 圈，一格不多一格不少。
	if want := wallRingStart(4) * wallSlots; len(seen) != want {
		t.Fatalf("a %d×%d patch holds %d cells, want %d", 7, 7, len(seen), want)
	}
	// 300 首铺到第 2 圈，四周再留一圈空位给续取的歌。
	if got := wallExtent(300); got != 3 {
		t.Errorf("300 songs keep %d blocks around the middle, want 3", got)
	}
}

// 墙往四周长，不是只往右下：中心一块之后的块左右上下都有。
func TestWallGrowsInAllDirections(t *testing.T) {
	var left, right, up, down bool
	for k := wallSlots; k < 200; k++ {
		bx, by, _ := wallCellOf(k)
		left, right = left || bx < 0, right || bx > 0
		up, down = up || by < 0, down || by > 0
	}
	if !left || !right || !up || !down {
		t.Fatalf("the wall grows left %v right %v up %v down %v", left, right, up, down)
	}
}

// 队列变长时已经上墙的封面不挪位：同一格还是同一首，新歌只填空位。
func TestWallKeepsCoversInPlaceAsTheQueueGrows(t *testing.T) {
	cell := func(n, song int) ([2]int, int, bool) {
		for bx := -3; bx <= 3; bx++ {
			for by := -3; by <= 3; by++ {
				for s := range wallSlots {
					if wallSongAt(bx, by, s, n) == song {
						return [2]int{bx, by}, s, true
					}
				}
			}
		}
		return [2]int{}, 0, false
	}
	for song := range 40 {
		before, slot, ok := cell(40, song)
		if !ok {
			t.Fatalf("song %d is not on the wall", song)
		}
		after, afterSlot, ok := cell(48, song)
		if !ok || before != after || slot != afterSlot {
			t.Fatalf("song %d moved from %v slot %d to %v slot %d when the queue grew",
				song, before, slot, after, afterSlot)
		}
	}
	// 末尾那首之后的格子是空位，新歌正好落在那里。
	bx, by, s := wallCellOf(40)
	if got := wallSongAt(bx, by, s, 40); got != -1 {
		t.Errorf("the cell after 40 songs is song %d, want an empty slot", got)
	}
	if got := wallSongAt(bx, by, s, 41); got != 40 {
		t.Errorf("the 41st song sits in slot %d, want the next empty cell", got)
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
