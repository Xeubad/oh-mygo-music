package app

import (
	"fmt"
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

// wallFilled 是按 n 首、镜头停在 (camX,camY) 时落好位的墙。
func wallFilled(n int, camX, camY float64) *wallState {
	ws := &wallState{}
	ws.syncCells(n, camX, camY, 1200, 800, 80, 8)
	return ws
}

// 落位不重不漏：每首占一格，每格只坐一首，两边的表互相对得上。
func TestWallPlacementIsUnique(t *testing.T) {
	for _, n := range []int{0, 1, 12, 40, 108, 300} {
		ws := wallFilled(n, 0, 0)
		if len(ws.cells) != n {
			t.Fatalf("%d songs place %d cells", n, len(ws.cells))
		}
		seen := map[[3]int]bool{}
		for k, ref := range ws.cells {
			key := [3]int{ref.bx, ref.by, ref.slot}
			if !ref.ok || seen[key] {
				t.Fatalf("n=%d: cell %v holds more than one song", n, key)
			}
			seen[key] = true
			if back, ok := ws.slotOf(ref); !ok || back != k {
				t.Fatalf("n=%d: cell %v says slot %d, want %d", n, key, back, k)
			}
		}
	}
}

// 视野外的格子只是离得近，不等于看得见：补一首时先坐进视口里的空格，
// 而不是离视野中心更近却整张画在框外的那格。
func TestWallFillsTheViewportBeforeItsMargin(t *testing.T) {
	const p, gap = 80, 8
	// 1200×800 视口、镜头 (-880,-560)：视野是 x −880…320、y −560…240。
	// 这 12 格已经坐满，剩下的空格里 (-1,0,6) 离视野中心更近，但它的矩形是
	// (−320,240)，正好整张落在视口下边之外；(-1,−1,1) 在 (−640,−640)，虽然
	// 离得远，却有一角露在视口左上。
	occupied := []wallRef{
		{-1, -1, 10, true}, {-1, -1, 5, true}, {-1, -1, 11, true}, {-1, -1, 6, true},
		{-1, 0, 2, true}, {-1, -1, 7, true}, {-1, -1, 2, true}, {-1, 0, 1, true},
		{-1, 0, 3, true}, {-1, -1, 3, true}, {-1, -1, 9, true}, {0, -1, 5, true},
	}
	ws := &wallState{}
	for _, ref := range occupied {
		ws.place(ref)
	}
	ws.syncCells(len(occupied)+1, -880, -560, 1200, 800, p, gap)
	if got := ws.cellAt(len(occupied)); got != (wallRef{-1, -1, 1, true}) {
		t.Fatalf("the added cover went to %v, want the visible gap (-1,-1,1)", got)
	}
}

// 视野里或紧挨着视野的空槽还没坐满就接着要；坐满了就停手。
func TestWallGapNear(t *testing.T) {
	// 队列为空时整面墙都是空槽。
	if !(&wallState{}).wallGapNear(0, 0, 1200, 800, 80, 8) {
		t.Error("an empty queue has nothing to show, so the wall should ask")
	}
	// 一首首补到视野里坐满，就不要了。
	ws := &wallState{}
	for n := 1; n <= 400 && ws.wallGapNear(0, 0, 1200, 800, 80, 8); n++ {
		ws.syncCells(n, 0, 0, 1200, 800, 80, 8)
	}
	if ws.wallGapNear(0, 0, 1200, 800, 80, 8) {
		t.Fatal("the wall still asks with every slot in view taken")
	}
	// 镜头滚到墙外，露出来的又是空槽。
	if !ws.wallGapNear(4000, 4000, 1200, 800, 80, 8) {
		t.Error("the empty wall beyond the covers does not count as its end")
	}
}

// 墙往四周长，不是只往右下：镜头停在中间时，四个方向都会铺到。
func TestWallGrowsInAllDirections(t *testing.T) {
	ws := wallFilled(200, 0, 0)
	var left, right, up, down bool
	for _, ref := range ws.cells {
		left, right = left || ref.bx < 0, right || ref.bx > 0
		up, down = up || ref.by < 0, down || ref.by > 0
	}
	if !left || !right || !up || !down {
		t.Fatalf("the wall grows left %v right %v up %v down %v", left, right, up, down)
	}
}

// 队列变长时已经上墙的封面不挪位：新歌只填空槽，一个旧格子都不改。
func TestWallKeepsCoversInPlaceAsTheQueueGrows(t *testing.T) {
	ws := wallFilled(40, 0, 0)
	before := slices.Clone(ws.cells)
	ws.syncCells(48, 0, 0, 1200, 800, 80, 8)
	if len(ws.cells) != 48 {
		t.Fatalf("the wall grew to %d cells, want 48", len(ws.cells))
	}
	for k := range before {
		if ws.cells[k] != before[k] {
			t.Fatalf("song %d moved from %v to %v when the queue grew", k+1, before[k], ws.cells[k])
		}
	}
	// 追加的 8 首都在空槽里，没有踩着旧卡。
	taken := map[wallRef]bool{}
	for _, ref := range before {
		taken[ref] = true
	}
	for k := 40; k < 48; k++ {
		if taken[ws.cells[k]] {
			t.Fatalf("the new song %d landed on a cover already up", k+1)
		}
	}
	// 视角没变时，分批补进的歌和一次铺完整份队列应落在相同的格子。
	if !slices.Equal(ws.cells, wallFilled(48, 0, 0).cells) {
		t.Fatal("loading the same queue in batches changed the order of the outer covers")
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

// wallpaperByPairs 是分桶之前的逐对比法，留作对照：新实现必须和它逐项一致。
func wallPairwiseOrder(queue []music.Track, order []int, at int) []int {
	same := func(a, b music.Track) bool {
		if a.Source != "" && a.ID != "" && a.Source == b.Source && a.ID == b.ID {
			return true
		}
		return sameRecording(a, b)
	}
	vis := make([]int, 0, len(order))
	for pos, qidx := range order {
		if qidx < 0 || qidx >= len(queue) {
			continue
		}
		tr := queue[qidx]
		dup := -1
		for i, kept := range vis {
			if same(queue[order[kept]], tr) {
				dup = i
				break
			}
		}
		if pos == at && dup >= 0 {
			vis[dup] = pos
			kept := vis[:0]
			for _, p := range vis {
				if p == pos || !same(queue[order[p]], tr) {
					kept = append(kept, p)
				}
			}
			vis = kept
			continue
		}
		if dup < 0 {
			vis = append(vis, pos)
		}
	}
	return vis
}

// 分桶去重和逐对比法给出同一份顺序：大小写、长 s 与开尔文符号之类的折叠、
// 歌手写法、时长差和 Live 版本都要照旧判断。
func TestWallVisibleOrderMatchesPairwise(t *testing.T) {
	build := func() []music.Track {
		base := func(id, name, artist string, dur int64) music.Track {
			tr := song(id, name, artist)
			tr.Duration = dur
			return tr
		}
		live := base("live", "同一首（Live）", "歌手", 191000)
		live.Source = "fake"
		zero := base("zero", "未知时长", "歌手", 0)
		zero.Source = "fake"
		hall := base("hall", "同一首（Live）", "歌手", 191000)
		hall.Source = "fake"
		studio := base("studio", "同一首", "歌手", 180000)
		studio.Source = "fake"
		long := base("x", "Song", "A / B", 200000)
		short := base("y", "song", "B, A", 203000)
		return []music.Track{
			base("a", "同一首", "歌手", 200000),
			long,
			short,
			base("b", "另一首", "歌手", 200000),
			base("a2", "同一首", "歌手", 204000),
			live,
			base("a3", "同一首", "歌手", 206000),
			studio,
			hall,
			zero,
			base("", "空身份", "歌手", 200000),
			base("", "空身份", "歌手", 200000),
			base("c", "ſong Bird", "歌手", 200000),
			base("d", "Song Bird", "歌手", 200000),
			base("e", "Keep It", "歌手", 200000),
			base("f", "Keep It", "歌手", 200000),
			base("g", "", "歌手", 200000),
			base("h", "", "歌手", 200000),
			base("i", "同一首", "", 200000),
			base("j", "同一首", "", 200000),
		}
	}
	queue := build()
	order := make([]int, len(queue))
	for i := range order {
		order[i] = i
	}
	check := func(at int, order []int) {
		t.Helper()
		want := wallPairwiseOrder(queue, order, at)
		got := wallVisibleOrder(queue, order, at)
		if !slices.Equal(got, want) {
			t.Fatalf("at %d order %v: wall order = %v, want %v", at, order, got, want)
		}
	}
	for at := -1; at < len(order); at++ {
		check(at, order)
	}
	// 播放顺序被打乱、混进无效下标时同样一致。
	mixed := []int{17, 3, 0, 99, 5, 5, -2, 12, 1, 11, 9, 4, 7, 15, 2, 19, 6, 14, 8, 10, 13, 16, 18}
	for at := -1; at < len(mixed); at++ {
		check(at, mixed)
	}
}

// 上千首的墙每切一次歌都要重算一遍可见顺序，逐对比法在这里是一百多毫秒。
func BenchmarkWallVisibleOrderLarge(b *testing.B) {
	queue := make([]music.Track, 1691)
	for i := range queue {
		queue[i] = song(fmt.Sprint(i), fmt.Sprintf("歌%04d", i), "歌手")
	}
	order := make([]int, len(queue))
	for i := range order {
		order[i] = i
	}
	for n := range b.N {
		wallVisibleOrder(queue, order, n%len(order))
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
