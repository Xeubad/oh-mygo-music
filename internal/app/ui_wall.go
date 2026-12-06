package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// 封面墙：12×8 单元的模板拼贴，当前歌在墙里放大成 6×6 大卡，点别的封面
// 原位展开、周围让位，镜头用弹簧跟过去。版式与手感和 MyMusic 的墙一致。
//
// 墙的世界坐标以格距 p 为单位，镜头位置是可见区域左上角。卡片每帧按
// 世界坐标减镜头摆放，命中用同一套换算，动画中也不会点错。

// wallState 是墙的镜头、展开位置和手势。
type wallState struct {
	cam  wallCamera
	last time.Time

	// expanded 是墙里展开的大卡：块坐标、块内位、队列项身份。
	expanded bool
	expBX    int
	expBY    int
	expSlot  int
	expID    uint64

	// playingID 是上次看到的播放项，用来识别真正的切歌。
	playingID uint64

	// drag 是这次按下的手势，nil 表示没有按着。
	drag *wallDrag

	// hover 是悬停的卡片，用来提亮。
	hover wallRef

	// anims 是正在重排的块：展开/换卡时旧块复原、新块让位，用弹簧过渡。
	anims map[wallBlock]*wallBlockAnim
	// now 是当前帧的时间，命中与动画都按它取几何。
	now time.Time
	// lyricAt 是这轮歌词开始淡入的时刻，lyricSeen 表示已经起过淡入。
	lyricAt   time.Time
	lyricSeen bool
	// exits 是刚退出展开的卡片和时刻：各自的遮罩在 300ms 里加回来。
	exits map[wallRef]time.Time
	// followNow 是 Esc 从预览回到当前歌大卡的请求，在下一帧按实际格距执行。
	followNow bool

	settingsOpen bool
}

// wallDrag 是一次按下：起点、当时的镜头、最后移动的位置和时间。
type wallDrag struct {
	at       ui.Point
	down     wallRef
	cam      wallPoint
	time     time.Time
	last     ui.Point
	lastAt   time.Time
	maxDist  float32
	dragging bool
}

// wallRef 指向墙上的一个海报位。
type wallRef struct {
	bx, by, slot int
	ok           bool
}

// wallPitch 是墙的格距和缝：窗口越大格子越大，1200×800 用 80，1440×900
// 用 96；视角设置再乘一档。
func wallPitch(w, h float32, zoom string) (p, gap float32) {
	p = max(80, min(min(w/15, (h-300)/6.25), 96))
	switch zoom {
	case "far":
		p *= 0.85
	case "near":
		p *= 1.15
	}
	return p, 8
}

// wallCenterTarget 是把 r 放到墙面区域 w×h 中央时的镜头位置。
func wallCenterTarget(r wallRect, w, h float32) wallPoint {
	return wallPoint{float64(r.centerX() - w/2), float64(r.centerY() - h/2)}
}

// wallBlockCells 是一块的 12 个位：展开的那块用重排，其余用模板。
func wallBlockCells(bx, by int, ws *wallState) [wallSlots]wallCell {
	if ws.expanded && ws.expBX == bx && ws.expBY == by {
		return wallReflowCells(wallTemplateOf(bx, by), wallMirrorOf(bx, by), ws.expSlot)
	}
	return wallSlotCells(bx, by)
}

// cellsAt 是这一帧画在哪：正在重排的块取弹簧的中间值，其余用整格布局。
func (ws *wallState) cellsAt(bx, by int) [wallSlots]wallCellF {
	if an := ws.anims[wallBlock{bx, by}]; an != nil {
		cells, _ := an.cells(ws.now)
		return cells
	}
	return wallCellsF(wallBlockCells(bx, by, ws))
}

// startBlockAnim 让一块从 from 弹到当前布局；目标没变就撤掉旧动画。
// 同一块还在动时沿用当帧速度，改目标不跳也不顿。
func (ws *wallState) startBlockAnim(bx, by int, from [wallSlots]wallCellF) {
	to := wallCellsF(wallBlockCells(bx, by, ws))
	key := wallBlock{bx, by}
	same := true
	for i := range from {
		if from[i] != to[i] {
			same = false
			break
		}
	}
	if same {
		delete(ws.anims, key)
		return
	}
	var vel [wallSlots][4]float64
	if old := ws.anims[key]; old != nil {
		_, vel = old.cells(ws.now)
	}
	if ws.anims == nil {
		ws.anims = map[wallBlock]*wallBlockAnim{}
	}
	ws.anims[key] = &wallBlockAnim{from: from, to: to, vel: vel, start: ws.now}
}

// wallRefWorld 在世界坐标里找点下的海报位，渲染和命中共用。wallWorldF 给的
// 是整张墙上的绝对坐标，所以这里要和 wx/wy 比，不能和块内坐标比。
// 动画中的卡片会略微越过块边界，所以连同相邻块一起找；命中取绘制顺序最上面
// 的那张：普通卡按块 (by, bx) 与 slot 先后，大卡在所有卡之后画。
func wallRefWorld(wx, wy float64, p, gap float32, n, cols, rows int, ws *wallState) wallRef {
	bw, bh := float64(wallBlockW)*float64(p), float64(wallBlockH)*float64(p)
	pbx, pby := int(math.Floor(wx/bw)), int(math.Floor(wy/bh))
	var best wallRef
	var bestOrder [4]int
	top := func(order [4]int) bool {
		if !best.ok {
			return true
		}
		for i := range order {
			if order[i] != bestOrder[i] {
				return order[i] > bestOrder[i]
			}
		}
		return false
	}
	for by := pby - 1; by <= pby+1; by++ {
		for bx := pbx - 1; bx <= pbx+1; bx++ {
			cells := ws.cellsAt(bx, by)
			bigSlot := -1
			if ws.expanded && bx == ws.expBX && by == ws.expBY {
				bigSlot = ws.expSlot
			}
			for s, c := range cells {
				if wallSongAt(bx, by, s, n, cols, rows) < 0 {
					continue
				}
				r := wallWorldF(bx, by, c, p, gap)
				if wx < float64(r.X) || wx > float64(r.X+r.W) || wy < float64(r.Y) || wy > float64(r.Y+r.H) {
					continue
				}
				order := [4]int{0, by, bx, s}
				if s == bigSlot {
					order = [4]int{1, by, bx, s}
				}
				if top(order) {
					best, bestOrder = wallRef{bx, by, s, true}, order
				}
			}
		}
	}
	return best
}

// wallNearestCopy 找离墙面中心最近的、坐 song 的海报位。
func wallNearestCopy(song int, ws *wallState, viewW, viewH float32, n, cols, rows int, p, gap float32) wallRef {
	cx, cy := ws.cam.x+float64(viewW)/2, ws.cam.y+float64(viewH)/2
	best, bestD := wallRef{}, math.Inf(1)
	for by := range rows {
		for bx := range cols {
			cells := wallSlotCells(bx, by)
			for s := range cells {
				if wallSongAt(bx, by, s, n, cols, rows) != song {
					continue
				}
				r := wallWorld(bx, by, cells[s], p, gap)
				d := math.Hypot(float64(r.centerX())-cx, float64(r.centerY())-cy)
				if d < bestD {
					best, bestD = wallRef{bx, by, s, true}, d
				}
			}
		}
	}
	return best
}

// wallExpand 在 ref 原位展开大卡，并把镜头移到它上面。animate 时旧块
// 复原、新块让位各走一条弹簧，从当帧显示的矩形接着走，位置不跳。
func (a *app) wallExpand(ref wallRef, viewW, viewH float32, p, gap float32, id uint64, animate bool) {
	ws := &a.wallState
	oldBX, oldBY, oldSlot, was := ws.expBX, ws.expBY, ws.expSlot, ws.expanded
	var fromOld [wallSlots]wallCellF
	if was {
		fromOld = ws.cellsAt(oldBX, oldBY)
	}
	fromNew := ws.cellsAt(ref.bx, ref.by)
	ws.expanded, ws.expBX, ws.expBY, ws.expSlot = true, ref.bx, ref.by, ref.slot
	ws.expID = id
	// 卡框换了，歌词重新等一次落定；旧卡的遮罩从零开始加回来。
	ws.lyricAt, ws.lyricSeen = time.Time{}, false
	if animate && was && (oldBX != ref.bx || oldBY != ref.by || oldSlot != ref.slot) {
		if ws.exits == nil {
			ws.exits = map[wallRef]time.Time{}
		}
		ws.exits[wallRef{oldBX, oldBY, oldSlot, true}] = ws.now
	}
	cells := wallReflowCells(wallTemplateOf(ref.bx, ref.by), wallMirrorOf(ref.bx, ref.by), ref.slot)
	target := wallCenterTarget(wallWorldF(ref.bx, ref.by, wallCellsF(cells)[ref.slot], p, gap), viewW, viewH)
	if animate {
		if was && (oldBX != ref.bx || oldBY != ref.by) {
			ws.startBlockAnim(oldBX, oldBY, fromOld)
		}
		ws.startBlockAnim(ref.bx, ref.by, fromNew)
		ws.cam.animateTo(target)
	} else {
		ws.anims = nil
		ws.cam.snapTo(target)
	}
}

// wallPane 用墙填满正在播放页签以下的区域。
func (a *app) wallPane(c *ui.Context, tr *music.Track, art *artwork, accent ui.Color, w, h float32, pointerIn bool) {
	top := topBar(c) + npTabsHeight
	a.wall(c, top, w, h-top)
	a.npRise(reveal(npTabsRow(c, w), pointerIn), 0).Children(func() { a.paneTabs(c) })
	// 墙内设置的入口在右上角，和页签同一行。
	a.npRise(reveal(ui.Row(c.Key("wall-tools")).Absolute().Top(topBar(c)).Right(24).
		Height(npTabsHeight).AlignItems(ui.Center), pointerIn), 0).Children(func() {
		b := iconButton(c.Key("wall-settings"), iconSettings, 17, white.Alpha(0.7), T("Wall Settings"))
		if b.Clicked() {
			a.wallState.settingsOpen = !a.wallState.settingsOpen
		}
	})
	if a.wallState.settingsOpen {
		a.wallSettings(c)
	}
}

// wall 是墙的渲染与输入：镜头推进、可见卡片、大卡和手势。
func (a *app) wall(c *ui.Context, y, w, h float32) {
	pl, ws := a.pl, &a.wallState
	now := c.Now()
	ws.now = now
	// 系统「减少动画」下卡片和镜头直接到位，文字也直接显示。
	animate := !c.Preferences().ReduceMotion
	dt := 0.0
	if !ws.last.IsZero() {
		dt = now.Sub(ws.last).Seconds()
	}
	ws.last = now
	ws.cam.step(dt)
	// 停稳的块撤掉动画；镜头或任一卡片还在动就继续要帧。
	for k, an := range ws.anims {
		if an.settled(now) {
			delete(ws.anims, k)
		}
	}
	if ws.cam.moving() || len(ws.anims) > 0 {
		c.Invalidate()
	}

	queue := pl.Queue()
	n := len(queue)
	area := ui.Box(c.Key("wall")).Absolute().Top(y).Left(0).Right(0).Bottom(0).Clip()
	if a.settings.WallTint {
		if art := a.npArt; art != nil {
			area.Background(art.tint.Mix(ui.RGB(8, 13, 18), 0.82))
		}
	} else {
		area.Background(ui.Hex("#080D12"))
	}
	if n == 0 {
		area.Children(func() {
			ui.Text(c, T("Up Next")).FontSize(14).TextColor(white.Alpha(0.4)).
				Absolute().Left(w/2 - 40).Top(h/2 - 10)
		})
		return
	}

	p, gap := wallPitch(w, y+h, a.settings.WallZoom)
	cols, rows := wallPeriod(n)
	playing := -1
	if order, at := pl.PlayOrder(); at >= 0 && at < len(order) {
		playing = order[at]
	}
	var playingID uint64
	if playing >= 0 {
		playingID = pl.QueueEntryID(playing)
	}
	// Esc 从预览回到当前歌：找最近的副本，走同一条展开动画，不经过空态。
	if ws.followNow {
		ws.followNow = false
		if playing >= 0 {
			if ref := wallNearestCopy(playing, ws, w, h, n, cols, rows, p, gap); ref.ok {
				a.wallExpand(ref, w, h, p, gap, playingID, ws.expanded && animate)
			}
		}
	}
	// 初次进入，或跟随开启时真的切了歌：展开新的当前曲目并跟过去。
	follow := !a.settings.WallFollowOff
	if playing >= 0 && (!ws.expanded || (follow && playingID != ws.playingID)) {
		if ref := wallNearestCopy(playing, ws, w, h, n, cols, rows, p, gap); ref.ok {
			a.wallExpand(ref, w, h, p, gap, playingID, ws.expanded && animate)
		}
	}
	// 展开项已不在队列里：回到当前曲目。
	if ws.expanded && !a.wallHasEntry(ws.expID) {
		ws.expanded = false
		if playing >= 0 {
			if ref := wallNearestCopy(playing, ws, w, h, n, cols, rows, p, gap); ref.ok {
				a.wallExpand(ref, w, h, p, gap, playingID, false)
			}
		}
	}
	ws.playingID = playingID
	// 歌词等大卡自己落定、且真的有一句可唱时再淡入；晚到的歌词不会被
	// 直接亮出来，旁边的卡片还在动也不耽误。
	lyricAlpha := float32(1)
	if !animate {
		ws.lyricAt, ws.lyricSeen = time.Time{}, false
	} else if ws.expanded {
		cur := -1
		if tr := pl.Current(); tr != nil {
			lines, _ := pl.Lyrics()
			cur = lyrics.Index(a.displayedLyrics(tr, lines), a.lyricPosition())
		}
		switch {
		case cur < 0:
			ws.lyricAt, ws.lyricSeen, lyricAlpha = time.Time{}, false, 0
		case !ws.cardSettled(now):
			ws.lyricAt, ws.lyricSeen, lyricAlpha = time.Time{}, false, 0
		default:
			if !ws.lyricSeen {
				ws.lyricSeen, ws.lyricAt = true, now
			}
			lyricAlpha = wallSettleSpring(now.Sub(ws.lyricAt).Seconds())
			if lyricAlpha < 1 {
				c.Invalidate()
			}
		}
	}
	// 刚退出展开的卡，遮罩在 300ms 里各自渐渐加回来。
	for ref, at := range ws.exits {
		if now.Sub(at) >= 300*time.Millisecond {
			delete(ws.exits, ref)
		}
	}
	if len(ws.exits) > 0 {
		c.Invalidate()
	}

	// 悬停：指针下的卡片，拖动时不提亮。
	ws.hover = wallRef{}
	if !ws.cam.moving() && ws.drag == nil {
		if px, py, over := area.PointerPosition(); over {
			if ref := wallRefWorld(float64(px)+ws.cam.x, float64(py)+ws.cam.y, p, gap, n, cols, rows, ws); ref.ok {
				ws.hover = ref
				area.Cursor(ui.CursorPointer)
			}
		}
	}

	area.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			// 大卡里的按钮和进度条自己收下按下；墙的手势让开，免得抢走点击。
			if ws.expanded {
				cells := ws.cellsAt(ws.expBX, ws.expBY)
				r := wallWorldF(ws.expBX, ws.expBY, cells[ws.expSlot], p, gap)
				sx, sy := float32(float64(r.X)-ws.cam.x), float32(float64(r.Y)-ws.cam.y)
				if ev.X >= sx && ev.X <= sx+r.W && ev.Y >= sy && ev.Y <= sy+r.H {
					return false
				}
			}
			ws.drag = &wallDrag{
				at: ui.Point{X: ev.X, Y: ev.Y}, cam: ws.cam.position(), time: ev.Time,
				last: ui.Point{X: ev.X, Y: ev.Y}, lastAt: ev.Time,
				down: wallRefWorld(float64(ev.X)+ws.cam.x, float64(ev.Y)+ws.cam.y, p, gap, n, cols, rows, ws),
			}
			return true
		case ui.InputPointerMove:
			d := ws.drag
			if d == nil {
				return false
			}
			dx, dy := ev.X-d.at.X, ev.Y-d.at.Y
			if dist := float32(math.Hypot(float64(dx), float64(dy))); dist > d.maxDist {
				d.maxDist = dist
			}
			if !d.dragging && d.maxDist > 6 {
				// 越过拖动阈值才接管镜头：自动居中还在走时，按下不该先把它停住；
				// 从这一刻 1:1 跟手，前面几像素算容错。
				d.dragging = true
				d.at = ui.Point{X: ev.X, Y: ev.Y}
				d.cam = ws.cam.beginDrag()
			}
			if d.dragging {
				ws.cam.dragTo(wallPoint{X: d.cam.X - float64(ev.X-d.at.X), Y: d.cam.Y - float64(ev.Y-d.at.Y)})
			}
			d.last, d.lastAt = ui.Point{X: ev.X, Y: ev.Y}, ev.Time
			return true
		case ui.InputPointerUp:
			d := ws.drag
			ws.drag = nil
			if d == nil {
				return false
			}
			if ev.Canceled {
				return true
			}
			if d.dragging {
				// 松手前 80ms 的移动才带速度，停住再松手不甩。
				if ev.Time.Sub(d.lastAt) < 80*time.Millisecond {
					if span := ev.Time.Sub(d.lastAt).Seconds(); span > 1e-4 {
						ws.cam.flingFrom(
							float64(ev.X-d.last.X)/span,
							float64(ev.Y-d.last.Y)/span,
						)
					}
				}
				return true
			}
			if ev.Time.Sub(d.time) > 500*time.Millisecond {
				return true
			}
			// 用按下时的点与镜头找目标：镜头在按压期间继续走，也不会点错卡片。
			up := wallRefWorld(float64(d.at.X)+d.cam.X, float64(d.at.Y)+d.cam.Y, p, gap, n, cols, rows, ws)
			if up.ok && up == d.down {
				if !ws.expanded || up.bx != ws.expBX || up.by != ws.expBY || up.slot != ws.expSlot {
					if id := a.wallRefID(up, n, cols, rows); id != 0 {
						a.wallExpand(up, w, h, p, gap, id, animate)
					}
				}
			}
			return true
		case ui.InputScroll:
			// 先撤掉镜头旧目标，否则下一帧弹簧会把刚滚走的墙拉回去。
			ws.cam.beginDrag()
			ws.cam.dragTo(wallPoint{X: ws.cam.x - float64(ev.DX), Y: ws.cam.y - float64(ev.DY)})
			return true
		}
		return false
	})

	// 只构建与视口相交的块，四周多留两个格距，拖动时不露边。
	bw, bh := float64(wallBlockW)*float64(p), float64(wallBlockH)*float64(p)
	ov := 2 * float64(p)
	bx0 := int(math.Floor((ws.cam.x - ov) / bw))
	bx1 := int(math.Floor((ws.cam.x + float64(w) + ov) / bw))
	by0 := int(math.Floor((ws.cam.y - ov) / bh))
	by1 := int(math.Floor((ws.cam.y + float64(h) + ov) / bh))

	area.Children(func() {
		// 大卡最后画：重排途中周围卡片可能压到它，MyMusic 里大卡始终在最上层。
		var big struct {
			tr         *music.Track
			idx        int
			ref        wallRef
			r, final   wallRect
			playing    bool
			lyricAlpha float32
			radius     float32
			alpha      float32
			show       bool
		}
		for by := by0; by <= by1; by++ {
			for bx := bx0; bx <= bx1; bx++ {
				cells := ws.cellsAt(bx, by)
				target := wallBlockCells(bx, by, ws)
				for s, cell := range cells {
					song := wallSongAt(bx, by, s, n, cols, rows)
					if song < 0 {
						continue
					}
					world := wallWorldF(bx, by, cell, p, gap)
					r := wallRect{
						float32(float64(world.X) - ws.cam.x),
						float32(float64(world.Y) - ws.cam.y),
						world.W, world.H,
					}
					if r.right() < -p || r.X > w+p || r.bottom() < -p || r.Y > h+p {
						continue
					}
					ref := wallRef{bx, by, s, true}
					if ws.expanded && bx == ws.expBX && by == ws.expBY && s == ws.expSlot {
						// 内容按终态大卡排版，整体缩进当前卡框，扩张时不换行、不闪空。
						big.tr, big.idx, big.ref, big.r = &queue[song], song, ref, r
						big.final = wallWorldF(bx, by, wallCellsF(target)[s], p, gap)
						big.playing = song == playing
						big.lyricAlpha = lyricAlpha
						big.radius = wallRadius(cell, p)
						big.alpha = ws.cardFade(bx, by)
						big.show = true
						continue
					}
					a.wallPoster(c, &queue[song], song, ref, r, target[s], song == playing,
						ref == ws.hover, wallRadius(cell, p), ws.posterDimMul(ref))
				}
			}
		}
		if big.show {
			a.wallBigCard(c, big.tr, big.idx, big.ref, big.r, big.final, big.playing, big.lyricAlpha, big.radius, big.alpha)
		}
	})
}

// posterDimMul 是刚退出展开的卡片遮罩的进场系数：300ms 里从 0 加到 1。
// MyMusic 的旧卡不跟卡框共用弹簧，单独把染色遮罩淡回来。
func (ws *wallState) posterDimMul(ref wallRef) float32 {
	at, ok := ws.exits[ref]
	if !ok {
		return 1
	}
	return clamp01(float32(ws.now.Sub(at).Seconds() / 0.3))
}

// wallRefID 是海报位对应队列项的稳定身份。
func (a *app) wallRefID(ref wallRef, n, cols, rows int) uint64 {
	if !ref.ok {
		return 0
	}
	idx := wallSongAt(ref.bx, ref.by, ref.slot, n, cols, rows)
	if idx < 0 {
		return 0
	}
	return a.pl.QueueEntryID(idx)
}

// wallHasEntry 报告展开的队列项是否还在墙里。
func (a *app) wallHasEntry(id uint64) bool {
	for i := range a.pl.Queue() {
		if a.pl.QueueEntryID(i) == id {
			return true
		}
	}
	return false
}

// wallPoster 是墙上的一张普通封面：图、压暗、序号、底部歌名和歌手。
// radius 由调用方按动画中的格子算，重排时圆角跟着连续变化；dimMul 是
// 旧卡退出展开后遮罩的进场系数。
func (a *app) wallPoster(c *ui.Context, tr *music.Track, idx int, ref wallRef, r wallRect, cell wallCell, playing, hover bool, radius, dimMul float32) {
	short := min(cell.W, cell.H)
	pad, titleSize, artistSize := float32(12), float32(15), float32(12)
	if short >= 3 {
		pad, titleSize, artistSize = 16, 20, 14
	}
	key := fmt.Sprintf("wall-%d-%d-%d", ref.bx, ref.by, ref.slot)
	card := ui.Box(c.Key(key)).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(radius).
		Label(tr.Name).ContextMenu(a.songItems(tr, ""))
	card.Children(func() {
		px := wallCoverPixels(max(r.W, r.H))
		wallCover(c, bitmap(a.art.get(sized(tr.Album.ImageURL, px), false)), radius)
		// 压暗：非当前封面 44%，悬停 26%，当前副本 30%。
		dim := float32(0.44)
		switch {
		case playing:
			dim = 0.30
		case hover:
			dim = 0.26
		case a.settings.WallDimOff:
			dim = 0
		}
		if tr.Unavailable {
			dim = 0.66
		}
		dim *= dimMul
		if dim > 0 {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).
				Background(ui.RGBA(0, 0, 0, dim)).PassThrough()
		}
		// 底部渐变从四成高度铺下来，文字层压在上面，任何封面下都读得清。
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(r.H*0.55).Radius(radius).
			Gradient(ui.RGBA(0, 0, 0, 0.86), ui.Transparent, 0).PassThrough()
		ui.Column(c.Key("caption")).Absolute().Left(0).Right(0).Bottom(0).Padding(pad).Gap(4).
			PassThrough().Children(func() {
			ui.Text(c, tr.Name).FontSize(titleSize).FontWeight(700).TextColor(white.Alpha(0.96)).
				MaxLines(1).SingleLine()
			if names := tr.ArtistNames(); names != "" {
				ui.Text(c, names).FontSize(artistSize).FontWeight(500).
					TextColor(ui.Hex("#BDD9DF")).MaxLines(1).SingleLine()
			}
		})
		if !a.settings.WallIndexOff {
			ui.Row(c.Key("badge")).Absolute().Top(10).Left(10).Height(22).Padding(0, 8).Radius(7).
				Background(ui.Hex("#071A20").Alpha(0.8)).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%02d", idx+1)).FontSize(11).FontWeight(700).
					TextColor(ui.Hex("#B6ECF2"))
			})
		}
		if playing {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).
				Border(2, ui.Hex("#8DEAF3")).PassThrough()
		}
		if hover && !playing {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius).
				Border(1, white.Alpha(0.35)).PassThrough()
		}
	})
}

// wallBigCard 是墙里展开的 6×6 大卡：正在播的带歌词、进度和播控，别的
// 歌是预览，点卡内播放才切歌。r 是这一刻的矩形，final 是落定后的矩形：
// 内容按 final 排版再等比缩进 r（宽高取较小比例），展开途中文字不折行。
// lyricAlpha 是歌词自己的淡入进度，卡框落定后才从 0 开始。
func (a *app) wallBigCard(c *ui.Context, tr *music.Track, idx int, ref wallRef, r, final wallRect, playing bool, lyricAlpha, radius, alpha float32) {
	pad, titleSize, artistSize := float32(24), float32(46), float32(18)
	if final.W >= 520 {
		pad, titleSize, artistSize = 28, 56, 20
	}
	key := fmt.Sprintf("wall-card-%d-%d-%d", ref.bx, ref.by, ref.slot)
	card := ui.Box(c.Key(key)).Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(radius).
		Label(tr.Name).Clip().Border(2, ui.Hex("#8DEAF3").Alpha(0.85)).
		Shadow(0, 16, 40, -8, ui.RGBA(0, 0, 0, 0.48))
	card.Children(func() {
		bmp := bitmap(a.art.get(sized(tr.Album.ImageURL, 600), false))
		if bmp == nil {
			// 大图还没取回来时先用小档垫底，扩张途中不闪空。
			for _, px := range []int{400, 240} {
				if bmp = bitmap(a.art.get(sized(tr.Album.ImageURL, px), false)); bmp != nil {
					break
				}
			}
		}
		wallCover(c, bmp, radius)
		// 底部大面积渐变托住文字；预览卡封面保持清晰。
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(r.H*0.66).
			Gradient(ui.RGBA(0, 0, 0, 0.86), ui.Transparent, 0).PassThrough()
		// 宽扁的起点卡也要整块装下：两轴取较小比例，只缩不放。
		k := float32(1)
		if final.W > 0 && final.H > 0 {
			k = min(r.W/final.W, r.H/final.H, 1)
		}
		content := ui.Box(c.Key("wall-card-content")).Absolute().Left(0).Top(0).
			Size(final.W, final.H).TransformOrigin(0, 0).Scale(k, k).Opacity(alpha)
		content.Children(func() {
			// 从下方 12 DIP 升到位，和淡入同一条弹簧。
			inner := ui.Box(c.Key("wall-card-settle")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
				Translate(0, 12*(1-alpha))
			inner.Children(func() {
				if playing {
					a.wallBigPlaying(c, tr, idx, final, pad, radius, lyricAlpha)
				} else {
					a.wallBigPreview(c, tr, idx, final, pad, titleSize, artistSize)
				}
			})
		})
	})
}

// wallBigPreview 是别的歌的预览卡：来源胶囊在顶上，大标题、歌手和三个
// 操作贴在底部，和 MyMusic 的展开卡一致。
func (a *app) wallBigPreview(c *ui.Context, tr *music.Track, idx int, r wallRect, pad, titleSize, artistSize float32) {
	pl := a.pl
	h := float32(56)
	if r.W >= 520 {
		h = 60
	}
	ui.Row(c).Absolute().Left(pad).Top(pad).Height(28).Padding(0, 12).Radius(8).
		Background(ui.Hex("#062831").Alpha(0.86)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf("%s · %02d", T("Up Next"), idx+1)).FontSize(13).FontWeight(600).
			TextColor(ui.Hex("#B5F4FA")).SingleLine()
	})
	ui.Column(c).Absolute().Left(pad).Right(pad).Bottom(pad).Gap(6).Children(func() {
		ui.Text(c, tr.Name).FontSize(titleSize).FontWeight(700).TextColor(white.Alpha(0.96)).
			MaxLines(1).SingleLine()
		if names := tr.ArtistNames(); names != "" {
			ui.Text(c, names).FontSize(artistSize).FontWeight(500).
				TextColor(ui.Hex("#BDD9DF")).MaxLines(1).SingleLine()
		}
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			play := ui.ButtonBase(c.Key("wall-card-play")).Height(h).Radius(h/2).Padding(0, 22).
				Background(ui.Hex("#92F0FA")).Center().Label(T("Play")).FocusRing(false)
			play.Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconPlay).Size(20, 20).TextColor(ui.Hex("#00515D"))
					ui.Text(c, T("Play")).FontSize(16).FontWeight(600).TextColor(ui.Hex("#00515D"))
				})
			})
			if play.Clicked() {
				pl.Jump(idx)
			}
			next := ui.ButtonBase(c.Key("wall-card-next")).Height(h).Radius(h/2).Padding(0, 18).
				Background(ui.Hex("#007C8B")).Center().Label(T("Play Next")).FocusRing(false)
			next.Children(func() {
				ui.Text(c, T("Play Next")).FontSize(16).FontWeight(600).TextColor(ui.Hex("#D0FAFF"))
			})
			if next.Clicked() {
				if idx >= 0 && idx < len(pl.Queue()) {
					pl.PlayNext(pl.Queue()[idx])
				}
			}
			more := ui.ButtonBase(c.Key("wall-card-more")).Size(h, h).Radius(h / 2).
				Background(ui.Hex("#173139").Alpha(0.9)).Center().Label(T("More")).FocusRing(false)
			more.Children(func() {
				ui.Icon(c, iconMore).Size(22, 22).TextColor(ui.Hex("#B3ECF4"))
			})
			if more.Clicked() {
				a.songMenu(c.Key("wall-card-menu"), tr, 20, ui.Hex("#B3ECF4"))
			}
		})
	})
}

// wallBigPlaying 是正在播放的卡：身份、歌词、进度和播控都在封面上。
// 歌词等卡框落定后单独淡入并上移 12 DIP，不跟卡片一起缩放变形。
func (a *app) wallBigPlaying(c *ui.Context, tr *music.Track, idx int, r wallRect, pad, radius float32, lyricAlpha float32) {
	pl := a.pl
	state := T("Now Playing")
	if !pl.Playing() {
		state = T("Paused")
	}
	ui.Column(c).Absolute().Left(pad).Right(pad).Bottom(pad).Gap(8).Children(func() {
		lines, _ := pl.Lyrics()
		lines = a.displayedLyrics(tr, lines)
		pos := a.lyricPosition()
		cur := lyrics.Index(lines, pos)
		// 预约下一句到点的刷新；首句还没到时 cur == -1，cur+1 正好指向它，
		// 墙静止也能到点开始显示，不用一直刷帧。
		if pl.Playing() && cur+1 < len(lines) {
			c.After(lines[cur+1].At - pos + 20*time.Millisecond)
		}
		switch {
		case cur >= 0 && lyricAlpha > 0:
			rise := 12 * (1 - lyricAlpha)
			ui.Text(c, linesText(lines, cur)).Lang(lyrics.Lang(lines)).FontSize(26).FontWeight(700).
				TextColor(ui.Hex("#D6FCFF")).MaxLines(2).Opacity(lyricAlpha).Translate(0, rise)
			if cur+1 < len(lines) {
				ui.Text(c, lines[cur+1].Text).Lang(lyrics.Lang(lines)).FontSize(15).
					TextColor(white.Alpha(0.42)).MaxLines(1).SingleLine().
					Opacity(lyricAlpha).Translate(0, rise)
			}
		case cur < 0:
			// 没有歌词时封面中央改用大歌名，卡里不空着。
			ui.Text(c, tr.Name).FontSize(40).FontWeight(700).TextColor(ui.Hex("#D6FCFF")).
				MaxLines(2).Margin(0, 10, 0, 10)
		}
		a.scrubber(c.Key("wall-card-scrub"), &a.npScrub, white.Alpha(0.22), ui.Hex("#9AEFF8"), 12, ui.Hex("#9AEFF8"))
		ui.Row(c).Gap(14).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			a.wallRoundButton(c, "wall-card-prev", iconPrev, 44, false, pl.Prev)
			a.wallPlayPause(c, 56, pl)
			a.wallRoundButton(c, "wall-card-next", iconNext, 44, false, pl.Next)
			more := ui.ButtonBase(c.Key("wall-card-more")).Size(44, 44).Radius(22).
				Background(ui.Hex("#173139").Alpha(0.9)).Center().Label(T("More")).FocusRing(false)
			more.Children(func() {
				ui.Icon(c, iconMore).Size(20, 20).TextColor(ui.Hex("#B3ECF4"))
			})
			if more.Clicked() {
				a.songMenu(c.Key("wall-card-menu"), tr, 20, ui.Hex("#B3ECF4"))
			}
		})
	})
	// 身份在顶部，和歌词、播控分开，暂停时位置不跳。
	ui.Column(c).Absolute().Left(pad).Right(pad).Top(pad).Gap(2).AlignItems(ui.Start).Children(func() {
		ui.Row(c).Height(26).Padding(0, 10).Radius(8).Background(ui.Hex("#062831").Alpha(0.8)).
			AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%s · %02d", state, idx+1)).FontSize(12).FontWeight(600).
				TextColor(ui.Hex("#B5F4FA")).SingleLine()
		})
		ui.Text(c, tr.Name).FontSize(18).FontWeight(700).TextColor(ui.Hex("#E8FDFF")).
			MaxLines(1).SingleLine()
		if names := tr.ArtistNames(); names != "" {
			ui.Text(c, names).FontSize(13).TextColor(ui.Hex("#B2D7DE")).MaxLines(1).SingleLine()
		}
	})
}

// wallPlayPause 是当前卡的主按钮：播放 / 暂停。
func (a *app) wallPlayPause(c *ui.Context, size float32, pl *player.Player) {
	b := ui.ButtonBase(c.Key("wall-card-toggle")).Size(size, size).Radius(size / 2).
		Background(ui.Hex("#92F0FA")).Center().Label(T("Play")).FocusRing(false)
	b.Children(func() {
		icon := iconPlay
		if pl.Playing() {
			icon = iconPause
		}
		ui.Icon(c, icon).Size(24, 24).TextColor(ui.Hex("#00515D"))
	})
	if b.Clicked() {
		pl.TogglePlay()
	}
}

// wallRoundButton 是当前卡两侧的深色圆形按钮。
func (a *app) wallRoundButton(c *ui.Context, key string, icon *ui.SVG, size float32, _ bool, act func()) {
	b := ui.ButtonBase(c.Key(key)).Size(size, size).Radius(size / 2).
		Background(ui.Hex("#173139").Alpha(0.9)).Center().Label(key).FocusRing(false)
	b.Children(func() {
		ui.Icon(c, icon).Size(20, 20).TextColor(ui.Hex("#B3ECF4"))
	})
	if b.Clicked() {
		act()
	}
}

// linesText 是当前歌词行，没有时为空。
func linesText(lines []lyrics.Line, cur int) string {
	if cur < 0 || cur >= len(lines) {
		return ""
	}
	return lines[cur].Text
}

// wallSettings floats the wall's display settings: how far the view goes,
// dimming the other covers, numbers, following the song and tinting from
// the cover. Every change applies at once and is kept on this device.
func (a *app) wallSettings(c *ui.Context) {
	s, ws := &a.settings, &a.wallState
	ui.Overlay(c, func() {
		ui.Box(c.Key("wall-settings-scrim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			OnClick(func() { ws.settingsOpen = false })
		panel := ui.Column(c.Key("wall-settings")).Absolute().Top(topBar(c)+40).Right(24).Width(280).
			Padding(16).Gap(12).Radius(16).Background(ui.Hex("#1b1e24")).Border(1, white.Alpha(0.12)).
			Shadow(0, 20, 48, -12, ui.RGBA(0, 0, 0, 0.55))
		panel.Children(func() {
			ui.Text(c, T("Display")).FontSize(14).FontWeight(700).TextColor(white)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, T("View")).FontSize(12).TextColor(white.Alpha(0.6))
				ui.Spacer(c)
				for _, m := range []struct{ zoom, label string }{
					{"far", T("Far")}, {"", T("Default")}, {"near", T("Near")},
				} {
					zoom, label := m.zoom, m.label
					on := s.WallZoom == zoom
					btn := ui.ButtonBase(c.Key("wall-zoom-"+zoom)).Padding(7, 9).Radius(8).FocusRing(false)
					if on {
						btn.Background(white.Alpha(0.2))
					}
					btn.Children(func() {
						ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(white.Alpha(0.9))
					})
					if btn.Clicked() {
						s.WallZoom = zoom
						s.save()
						// 格子大小变了，重新从当前歌居中，别停在旧偏移上。
						ws.expanded = false
						ws.cam.snapTo(ws.cam.position())
					}
				}
			})
			// Switch 的 Label 只是读屏标签，文字要另放一行左边。
			row := func(label string, sw func()) {
				ui.Row(c).Height(26).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).FontSize(12).TextColor(white.Alpha(0.85))
					ui.Spacer(c)
					sw()
				})
			}
			// 三项默认开，存反向字段。
			dim := !s.WallDimOff
			row(T("Dim Other Covers"), func() {
				if ui.Switch(c.Key("wall-dim"), &dim).Label(T("Dim Other Covers")).Changed() {
					s.WallDimOff = !dim
					s.save()
				}
			})
			index := !s.WallIndexOff
			row(T("Show Numbers"), func() {
				if ui.Switch(c.Key("wall-index"), &index).Label(T("Show Numbers")).Changed() {
					s.WallIndexOff = !index
					s.save()
				}
			})
			follow := !s.WallFollowOff
			row(T("Follow the Song"), func() {
				if ui.Switch(c.Key("wall-follow"), &follow).Label(T("Follow the Song")).Changed() {
					s.WallFollowOff = !follow
					s.save()
				}
			})
			row(T("Tint from the Cover"), func() {
				if ui.Switch(c.Key("wall-tint"), &s.WallTint).Label(T("Tint from the Cover")).Changed() {
					s.save()
				}
			})
		})
	})
}

// wallCoverPixels is how wide a wall cover is fetched: about twice its
// size, for the display's density, in the steps sources serve. A far
// view fetches smaller covers than a near one, and the card fetches a
// large one of its own, so a long queue fills in without pulling full
// covers for every cell.
func wallCoverPixels(size float32) int {
	switch {
	case size <= 160:
		return 240
	case size <= 320:
		return 400
	}
	return 600
}

// wallCover 铺满父元素。墙每帧按镜头重建卡片，不挂淡入动画，避免元素
// 身份变化让封面停在透明的第一帧。
func wallCover(c *ui.Context, bmp *ui.Bitmap, radius float32) {
	if bmp == nil {
		return
	}
	ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(radius)
}

// smoothstep goes from 0 at a to 1 at b, easing in and out.
func smoothstep(a, b, t float32) float32 {
	t = clamp01((t - a) / (b - a))
	return t * t * (3 - 2*t)
}

// wallRect 是墙面上的矩形。
type wallRect struct{ X, Y, W, H float32 }

func (r wallRect) right() float32   { return r.X + r.W }
func (r wallRect) bottom() float32  { return r.Y + r.H }
func (r wallRect) centerX() float32 { return r.X + r.W/2 }
func (r wallRect) centerY() float32 { return r.Y + r.H/2 }
