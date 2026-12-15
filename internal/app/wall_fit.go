package app

import "math"

// 单屏队列按可用宽度分到大卡两侧。先用默认视角决定是否放得下，
// 避免调视角时在单屏和可漫游的模板之间来回切换。
func wallFitCells(w, h, pitch float32, n int) []wallCellF {
	if n == 0 {
		return nil
	}
	base, gap := wallPitch(w, h, 1)
	p := float64(pitch)
	width := float64(w+gap) - 2*min(20, float64(w)/80)
	available := max(360, float64(h+gap)-136) // 顶部页签和底部工具各留 68。
	main := max(360, min(width*0.4, available*1.16))
	height := min(available, main*1.25)
	side := (width - main) / 2
	minSize := max(116, min(float64(base)*1.8, side/2))
	maxCols, maxRows := int(side/minSize), int(height/minSize)
	if n > 2 && n-1 > 2*maxCols*maxRows {
		return nil
	}

	// 拉近时允许横向平移，纵向止于工具栏。拉远时两翼仍利用空出来的宽度。
	zoom := p / float64(base)
	height = min(available, height*zoom)
	// 以初始 6×6 大卡的中心为原点，缩放窗口不必重置手动平移量。
	cells := make([]wallCellF, n)
	put := func(i int, x, y, cw, ch float64) {
		cells[i] = wallCellF{wallGrow/2 + x/p, wallGrow/2 + y/p, cw / p, ch / p}
	}
	if n <= 2 {
		cw := width * zoom / float64(n)
		for i := range n {
			put(i, (float64(i)-float64(n)/2)*cw, -height/2, cw, height)
		}
		return cells
	}
	main *= zoom
	side = (width*max(1, zoom) - main) / 2
	if zoom < 1 {
		maxCols = int(side / (minSize * zoom))
	}
	put(0, -main/2, -height/2, main, height)
	for dir, count := range []int{(n - 1) / 2, n / 2} {
		// 先按封面接近正方形选列数，再把余数均摊到各列。两侧从内向外排。
		cols := int(math.Round(math.Sqrt(float64(count) * side / height)))
		cols = min(maxCols, count, max(cols, (count+maxRows-1)/maxRows))
		cw := side / float64(cols)
		i := 2 - dir
		for col := range cols {
			rows := (count + col) / cols
			x := main/2 + float64(col)*cw
			if dir == 0 {
				x = -x - cw
			}
			ch := height / float64(rows)
			for row := range rows {
				put(i, x, -height/2+float64(row)*ch, cw, ch)
				i += 2
			}
		}
	}
	return cells
}

// 开墙时把最近的格子留给当前歌和相邻曲目。只改首帧落位，不改播放顺序，
// 后续插播、删除和电台续取都继续按原有格子与队列位置对应。
func (ws *wallState) placeAround(playing int) {
	if playing <= 0 {
		return
	}
	left, right := playing, playing+1
	positions := ws.cells
	ws.cells = make([]wallRef, len(positions))
	for _, ref := range positions {
		var k int
		if right == len(positions) || left >= 0 && playing-left < right-playing {
			k, left = left, left-1
		} else {
			k, right = right, right+1
		}
		ws.cells[k] = ref
		ws.taken[[3]int{ref.bx, ref.by, ref.slot}] = k
	}
}

// 适配排布只移动卡片，不换格子身份；缩放、键盘、指针和弹簧都取这份终态。
func (ws *wallState) targetCells(bx, by int) [wallSlots]wallCellF {
	if ws.fit == nil {
		return wallCellsF(wallBlockCells(bx, by, ws))
	}
	var cells [wallSlots]wallCellF
	for s := range cells {
		if k, ok := ws.slotOf(wallRef{bx, by, s, true}); ok {
			cells[s] = wallCellShift(ws.fit[k], -bx, -by)
		}
	}
	return cells
}

// 单屏排布会把卡片移出原来的块，绘制和命中都要包含这些块。
func (ws *wallState) fitBounds() (x0, x1, y0, y1 int) {
	for _, ref := range ws.cells {
		x0, x1 = min(x0, ref.bx), max(x1, ref.bx)
		y0, y1 = min(y0, ref.by), max(y1, ref.by)
	}
	return
}

func (ws *wallState) expansionTarget(ref wallRef, w, h, p, gap float32) wallPoint {
	if ws.fit != nil {
		// 双曲时并排展示，镜头对准整组封面的中心。
		return wallCenterTarget(wallWorld(0, 0, wallCell{0, 0, wallGrow, wallGrow}, p, gap), w, h)
	}
	cell := ws.targetCells(ref.bx, ref.by)[ref.slot]
	return wallCenterTarget(wallWorldF(ref.bx, ref.by, cell, p, gap), w, h)
}

func (ws *wallState) fitToView(n int, resized bool) {
	if !resized && ws.fitCount == n {
		return
	}
	ws.fitCount = n
	was := ws.fit != nil
	ws.fit = wallFitCells(ws.viewW, ws.viewH, ws.pitch, n)
	if !was && ws.fit == nil {
		return
	}
	// 旧动画的终点属于上一个窗口尺寸，不能在新排布上继续走。
	ws.anims = nil
	if ws.expanded {
		ref := wallRef{ws.expBX, ws.expBY, ws.expSlot, true}
		if k, ok := ws.slotOf(ref); ok && ws.fit != nil {
			ws.fit[0], ws.fit[k] = ws.fit[k], ws.fit[0]
		}
		if was != (ws.fit != nil) {
			ws.cam.snapTo(ws.expansionTarget(ref, ws.viewW, ws.viewH, ws.pitch, ws.gap))
		}
	}
}
