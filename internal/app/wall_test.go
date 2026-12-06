package app

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// wallApp is an app showing the wall of a queue of n songs, the at-th
// playing.
func wallApp(t *testing.T, n, at int) (*app, *ui.Tester) {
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

// A click on a cover plays its song; a drag that starts on one moves the
// wall and plays nothing.
func TestWallPlaysTheCoverClicked(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	r := find(t, tt, "歌003")
	drag(tt, r, -300, 200*time.Millisecond)
	if got := a.pl.Current().Name; got != "歌000" {
		t.Fatalf("a drag played %s", got)
	}
	if moved := find(t, tt, "歌003"); moved.X > r.X-280 || moved.X < r.X-320 {
		t.Fatalf("dragged by 300, the cover went from %v to %v", r.X, moved.X)
	}
	if err := tt.Click("歌005"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌005" {
		t.Errorf("playing %s, want 歌005", got)
	}
}

// While the song plays, the rows sway, and a click plays the cover where
// it shows, not where it would rest: near its edge, which is far from
// where its row rests.
func TestWallPlaysTheCoverSwaying(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	a.pl.Hold(0) // playing
	for range 8 {
		tt.Advance(time.Second)
		tt.Frame()
		r := find(t, tt, "歌005")
		sway := r.X - (a.wallState.shown.X + a.wallState.pan.X + 5*wallPitch)
		if sway > -12 && sway < 12 {
			continue
		}
		x := r.X + 4 // the edge its row leads with
		if sway > 0 {
			x = r.X + r.W - 4
		}
		tt.ClickAt(x, r.Y+r.H/2)
		tt.Frame()
		if got := a.pl.Current().Name; got != "歌005" {
			t.Fatalf("clicked at its edge, swayed %v, played %s", sway, got)
		}
		return
	}
	t.Fatal("the rows never swayed")
}

// Thrown, the wall glides on past where the pointer let it go, and stops
// at its edge rather than leaving it.
func TestWallGlidesAndStops(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	ws := &a.wallState
	from := ws.shown.X
	r := find(t, tt, "歌003")
	drag(tt, r, -240, 0)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if ws.shown.X > from-480 {
		t.Errorf("thrown 240 DIPs, the wall went from %v to %v", from, ws.shown.X)
	}
	// Thrown hard the other way, it stops with its first column in view.
	drag(tt, r, 3000, 0)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if first := find(t, tt, "歌000"); first.X < 0 || first.X > 100 {
		t.Errorf("the first column stopped at %v", first.X)
	}
}

// Two fingers on the trackpad move the wall with them, at once.
func TestWallFollowsTheTrackpad(t *testing.T) {
	_, tt := wallApp(t, 300, 0)
	r := find(t, tt, "歌003")
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 180, 60)
	tt.Frame()
	moved := find(t, tt, "歌003")
	if dx, dy := moved.X-r.X, moved.Y-r.Y; dx > -170 || dx < -190 || dy > -50 || dy < -70 {
		t.Errorf("scrolled by (180, 60), the cover moved by (%v, %v)", dx, dy)
	}
}

// The wall opens on the song playing, however far into the queue, and
// goes to the next one played when it is out of view.
func TestWallShowsTheSongPlaying(t *testing.T) {
	a, tt := wallApp(t, 300, 250)
	in := func(s string) bool {
		r, ok := tt.Find(s)
		return ok && r.X >= 0 && r.X+r.W <= 1200 && r.Y >= 0 && r.Y+r.H <= 800
	}
	if !in("歌250") {
		t.Fatal("the wall opened away from the song playing")
	}
	a.pl.Jump(20)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !in("歌020") {
		t.Error("the wall stayed away from the song played next")
	}
}

// 双击封面放大成大卡，卡里点播放放这首；Esc 收起大卡。
func TestWallCardOpensAndPlays(t *testing.T) {
	a, tt := wallApp(t, 20, 0)
	r := find(t, tt, "歌003")
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()
	if !a.wallState.cardOpen {
		t.Fatal("a double click did not open the cover")
	}
	if _, ok := tt.Find(T("Play")); !ok {
		t.Fatalf("the card has no play button: %q", tt.Texts())
	}
	if err := tt.Click(T("Play")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌003" {
		t.Errorf("playing %s, want 歌003", got)
	}
	if a.wallState.cardOpen {
		t.Error("the card stayed open after playing")
	}
	// 再打开一张，Esc 收起。
	tt.ClickAt(x, y)
	tt.ClickAt(x, y)
	tt.Frame()
	if !a.wallState.cardOpen {
		t.Fatal("the card did not open again")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.wallState.cardOpen {
		t.Error("Escape left the card open")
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
			a.art.art[sized(url, 240)] = &artwork{bmp: solidBitmap(colors[i%len(colors)]), tint: colors[i%len(colors)]}
		}
		tt.Advance(time.Second)
		tt.Frame()
		saveFrame(t, dir, fmt.Sprintf("wall-%d.png", n), tt.Image())
		// Scrolled up halfway into the frost.
		tt.Scroll(600, 600, 0, 70)
		tt.Frame()
		saveFrame(t, dir, fmt.Sprintf("wall-%d-up.png", n), tt.Image())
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

// 墙内设置：视角、关灯、序号、跟随和染色改了立即生效，也写进本机设置。
func TestWallSettingsApply(t *testing.T) {
	a, tt := wallApp(t, 40, 0)
	if err := tt.Click(T("Wall Settings")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find(T("Dim Other Covers")); !ok {
		t.Fatalf("no settings panel: %q", tt.Texts())
	}
	// 视角选「远」，封面从 112 缩到 88。
	before := find(t, tt, "歌000")
	if err := tt.Click(T("Far")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.WallZoom != "far" {
		t.Fatalf("the view is %q, want far", a.settings.WallZoom)
	}
	if got := find(t, tt, "歌000").W; got > before.W-20 {
		t.Errorf("a cover is %v wide after Far, was %v", got, before.W)
	}
	// 四项开关逐项翻转。
	for _, label := range []string{T("Dim Other Covers"), T("Show Numbers"), T("Follow the Song"), T("Tint from the Cover")} {
		clickSettingRole(t, tt, ui.RoleSwitch, label)
		tt.Frame()
	}
	if !a.settings.WallDim || !a.settings.WallIndex || !a.settings.WallFollowOff || !a.settings.WallTint {
		t.Errorf("settings after the switches: dim %v, numbers %v, follow off %v, tint %v",
			a.settings.WallDim, a.settings.WallIndex, a.settings.WallFollowOff, a.settings.WallTint)
	}
}

// 墙设置写进 settings.json，重新读出来还在。
func TestWallSettingsPersist(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.WallZoom = "near"
	a.settings.WallDim = true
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
	if got.WallZoom != "near" || !got.WallDim {
		t.Errorf("read back zoom %q, dim %v", got.WallZoom, got.WallDim)
	}
}

// 墙上的封面右键出歌曲菜单，和列表里右键看到的一样。
func TestWallRightClickMenu(t *testing.T) {
	a, tt := wallApp(t, 20, 0)
	// 先在列表里右键同一首，拿到菜单项。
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
	// 切到墙，右键同一首，菜单项应一致。
	a.npPane = paneWall
	tt.Frame()
	if err := tt.RightClick("歌003"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if onWall := tt.Menu(); !slices.Equal(inList, onWall) {
		t.Errorf("the wall menu %q differs from the list's %q", onWall, inList)
	}
}

// 关掉切歌跟随后，换一首歌不会把墙拉到新歌。
func TestWallFollowOffStaysPut(t *testing.T) {
	a, tt := wallApp(t, 300, 250)
	a.settings.WallFollowOff = true
	before := a.wallState.off
	a.pl.Jump(20)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if a.wallState.off != before {
		t.Errorf("the wall moved from %v to %v with following off", before, a.wallState.off)
	}
}

// 墙格按格子大小取小图：远的视角取 200，默认 240，近的 320；大卡另取大图。
func TestWallCoverPixels(t *testing.T) {
	for _, c := range []struct {
		zoom string
		want int
	}{{"far", 200}, {"", 240}, {"near", 320}} {
		tile, _ := wallMetrics(c.zoom)
		if got := wallCoverPixels(tile); got != c.want {
			t.Errorf("%q covers are fetched at %d px, want %d", c.zoom, got, c.want)
		}
	}
	if wallCoverPixels(144) >= 600 {
		t.Error("the card would show the wall's small cover enlarged")
	}
}
