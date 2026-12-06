package app

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// wallApp is an app showing the wall of a queue of n songs, the at-th
// playing.
func wallApp(t *testing.T, n, at int) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	var tracks []music.Track
	for i := range n {
		tracks = append(tracks, song(fmt.Sprint(i+1), fmt.Sprintf("歌%03d", i)))
	}
	a.pl.Cue(tracks)
	if at > 0 {
		a.pl.Jump(at)
	}
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneWall
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt
}

// find returns where the cover of the song named s shows, failing the
// test if it is not built.
func find(t *testing.T, tt *ui.Tester, s string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no cover of %s", s)
	}
	return r
}

// wallRectInView returns where a copy of song shows inside the window,
// for tests to click and drag it: the copies found by label may be off
// screen or move as the block reflows.
func wallRectInView(t *testing.T, a *app, song int) ui.Rect {
	t.Helper()
	const top = 64
	ws := &a.wallState
	n := len(a.pl.Queue())
	cols, rows := wallPeriod(n)
	p, gap := wallPitch(1200, 800, a.settings.WallZoom)
	for by := -3; by <= 3; by++ {
		for bx := -3; bx <= 3; bx++ {
			cells := wallBlockCells(bx, by, ws)
			for s := range cells {
				if wallSongAt(bx, by, s, n, cols, rows) != song {
					continue
				}
				w := wallWorld(bx, by, cells[s], p, gap)
				r := ui.Rect{
					X: float32(float64(w.X) - ws.cam.x),
					Y: float32(float64(w.Y)-ws.cam.y) + top,
					W: w.W, H: w.H,
				}
				// 点中心要在窗口里；卡片可以有一部分被边缘裁掉。
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				if r.W < 460 && cx > 8 && cx < 1192 && cy > top+8 && cy < 792 {
					return r
				}
			}
		}
	}
	t.Fatalf("no copy of song %d in view", song+1)
	return ui.Rect{}
}

// The wall opens with the song playing as a 6×6 card in the middle.
func TestWallOpensOnTheSongPlaying(t *testing.T) {
	a, tt := wallApp(t, 300, 150)
	if !a.wallState.expanded {
		t.Fatal("the wall opened with no card")
	}
	r := find(t, tt, "歌150")
	if r.W < 460 || r.H < 460 {
		t.Fatalf("the card of the song playing is %v×%v, want 6×6 cells", r.W, r.H)
	}
	if r.X < 0 || r.Y < 0 || r.X+r.W > 1200 || r.Y+r.H > 800 {
		t.Errorf("the card is off screen: %v", r)
	}
}

// A click on another cover opens it large without changing the song; the
// card's play button changes it.
func TestWallClickExpandsThenPlays(t *testing.T) {
	a, tt := wallApp(t, 40, 0)
	r := wallRectInView(t, a, 5)
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌000" {
		t.Fatalf("a click played %s, want the song already playing", got)
	}
	if !a.wallState.expanded {
		t.Fatal("the click did not open a card")
	}
	// 展开预览的大卡里有播放按钮。
	if err := tt.Click(T("Play")); err != nil {
		t.Fatalf("no play button on the preview card: %v", err)
	}
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌005" {
		t.Errorf("playing %s after the card's play, want 歌005", got)
	}
}

// 远处的块也能点：命中用和渲染同一套世界坐标，不只第一块管用。
func TestWallClicksACoverInAnotherBlock(t *testing.T) {
	a, tt := wallApp(t, 300, 40)
	r := wallRectInView(t, a, 41)
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if got, want := a.wallState.expID, a.pl.QueueEntryID(41); got != want {
		t.Fatalf("the click opened entry %d, want %d", got, want)
	}
}

// Dragging the wall moves it and plays nothing.
func TestWallDragDoesNotPlay(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	from := a.wallState.cam.position()
	r := wallRectInView(t, a, 5)
	drag(tt, r, -300, 200*time.Millisecond)
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌000" {
		t.Fatalf("a drag played %s", got)
	}
	if to := a.wallState.cam.position(); to.X <= from.X+100 {
		t.Errorf("dragged 300 left, the camera went from %v to %v", from, to)
	}
}

// Thrown, the wall glides on after the pointer lets go, then stops.
func TestWallGlidesAfterAThrow(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	r := wallRectInView(t, a, 5)
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.Press(x, y)
	for i := 1; i <= 5; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Move(x-float32(i)*40, y)
	}
	atRelease := a.wallState.cam.position()
	tt.Advance(16 * time.Millisecond)
	tt.Release(x-280, y)
	tt.Frame()
	for range 30 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	if a.wallState.cam.moving() {
		t.Error("the wall kept moving two seconds after the throw")
	}
	// 内容向左甩出，镜头朝相反方向继续走。
	if got := a.wallState.cam.position(); got.X <= atRelease.X {
		t.Errorf("thrown left, the wall stopped at %v from %v", got, atRelease)
	}
}

// The wall follows to the next song played, and stays put when following
// is off.
func TestWallFollowsTheSong(t *testing.T) {
	a, tt := wallApp(t, 300, 250)
	in := func(s string) bool {
		r, ok := tt.Find(s)
		return ok && r.X >= 0 && r.X+r.W <= 1200 && r.Y >= 0 && r.Y+r.H <= 800
	}
	if !in("歌250") {
		t.Fatal("the wall opened away from the song playing")
	}
	a.pl.Jump(20)
	for range 30 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	if !in("歌020") {
		t.Error("the wall stayed away from the song played next")
	}
	a.settings.WallFollowOff = true
	before := a.wallState.cam.position()
	a.pl.Jump(120)
	for range 30 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	if after := a.wallState.cam.position(); after != before {
		t.Errorf("with following off the wall moved from %v to %v", before, after)
	}
}

// A cover's right click opens the same song menu the list shows.
func TestWallRightClickMenu(t *testing.T) {
	a, tt := wallApp(t, 20, 0)
	a.npPane = paneQueue
	tt.Frame()
	if err := tt.RightClick("歌003"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	inList := tt.Menu()
	if len(inList) == 0 {
		t.Fatal("the list opened no menu")
	}
	a.npPane = paneWall
	tt.Frame()
	if err := tt.RightClick("歌003"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if onWall := tt.Menu(); fmt.Sprint(onWall) != fmt.Sprint(inList) {
		t.Errorf("the wall menu %q differs from the list's %q", onWall, inList)
	}
}

// 墙设置改了立即生效，也写进本机设置；三项默认开，存反向字段。
func TestWallSettingsApply(t *testing.T) {
	a, tt := wallApp(t, 40, 0)
	if err := tt.Click(T("Wall Settings")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find(T("Dim Other Covers")); !ok {
		t.Fatalf("no settings panel: %q", tt.Texts())
	}
	beforeP, _ := wallPitch(1200, 800, "")
	if err := tt.Click(T("Far")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.WallZoom != "far" {
		t.Fatalf("the view is %q, want far", a.settings.WallZoom)
	}
	if farP, _ := wallPitch(1200, 800, "far"); farP >= beforeP {
		t.Errorf("the far view's pitch is %v, the default's %v", farP, beforeP)
	}
	for _, label := range []string{T("Dim Other Covers"), T("Show Numbers"), T("Follow the Song")} {
		clickSettingRole(t, tt, ui.RoleSwitch, label)
		tt.Frame()
	}
	if !a.settings.WallDimOff || !a.settings.WallIndexOff || !a.settings.WallFollowOff {
		t.Errorf("settings after the switches: dim off %v, numbers off %v, follow off %v",
			a.settings.WallDimOff, a.settings.WallIndexOff, a.settings.WallFollowOff)
	}
}

// 墙设置写进 settings.json，重新读出来还在。
func TestWallSettingsPersist(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.WallZoom = "near"
	a.settings.WallDimOff = true
	if err := a.settings.save(); err != nil {
		t.Fatal(err)
	}
	var got settings
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.WallZoom != "near" || !got.WallDimOff {
		t.Errorf("read back zoom %q, dim off %v", got.WallZoom, got.WallDimOff)
	}
}

// 墙格按格子大小取图：小格 240，大格 400，大卡 600。
func TestWallCoverPixels(t *testing.T) {
	for _, c := range []struct {
		size float32
		want int
	}{{152, 240}, {472, 600}, {232, 400}} {
		if got := wallCoverPixels(c.size); got != c.want {
			t.Errorf("%v covers are fetched at %d px, want %d", c.size, got, c.want)
		}
	}
}

// With MM_FRAMES set, saves the wall of a long queue and a short one.
func TestWallFrames(t *testing.T) {
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, n := range []int{300, 7} {
		a, tt := wallApp(t, n, min(n-1, 40))
		colors := []ui.Color{ui.RGB(220, 120, 160), ui.RGB(90, 140, 220), ui.RGB(240, 200, 110), ui.RGB(120, 200, 170), ui.RGB(170, 120, 230)}
		for i := range a.pl.Queue() {
			url := fmt.Sprintf("art%d", i)
			a.pl.Queue()[i].Album.ImageURL = url
			giveCover(a, url, coverImage(colors[i%len(colors)], colors[(i+2)%len(colors)]))
		}
		if n == 300 {
			if a.art.get(sized("art0", 600), false) == nil {
				t.Fatal("the fixture cover is not in the cache")
			}
		}
		tt.Advance(time.Second)
		tt.Frame()
		saveFrame(t, dir, fmt.Sprintf("wall-%d.png", n), tt.Image())
		if n == 300 {
			// 展开另一张封面，看预览形态。
			r := wallRectInView(t, a, 41)
			tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			for range 20 {
				tt.Advance(50 * time.Millisecond)
				tt.Frame()
			}
			saveFrame(t, dir, "wall-preview.png", tt.Image())
		}
	}
}

// solidBitmap is a cover of col, lighter toward its foot.
func solidBitmap(col ui.Color) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		c := col.Mix(ui.RGB(255, 255, 255), float32(y)/64)
		for x := range 32 {
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
		}
	}
	return ui.NewBitmap(img)
}
