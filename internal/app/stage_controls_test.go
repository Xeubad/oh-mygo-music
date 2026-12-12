package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/i18n"
)

// 律动初始藏起播控，画面上移动鼠标后显现，静止两秒后同时收起上下控件。
func TestStageControlsFollowPointer(t *testing.T) {
	a, _ := stagePreviewSong()
	a.pl.Seek(15900 * time.Millisecond)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if _, ok := tt.Find("Progress"); ok {
		t.Fatal("stage controls showed before moving the pointer")
	}
	tt.MoveTo(ui.Point{X: 500, Y: 300})
	tt.Advance(250 * time.Millisecond)
	if _, ok := tt.Find("Progress"); !ok {
		t.Fatal("moving over the stage did not reveal playback controls")
	}
	if _, ok := tt.Find("Stage Style"); !ok {
		t.Fatal("moving over the stage did not reveal the top controls")
	}
	tt.Advance(3 * time.Second)
	if _, ok := tt.Find("Progress"); ok {
		t.Fatal("idle stage controls did not hide")
	}
	tt.MoveTo(ui.Point{X: 520, Y: 310})
	tt.Advance(250 * time.Millisecond)
	progress, ok := tt.Find("Progress")
	if !ok {
		t.Fatal("the second pointer move did not reveal playback controls")
	}
	tt.MoveTo(ui.Point{X: progress.X + progress.W/2, Y: progress.Y + progress.H/2})
	tt.Advance(4 * time.Second)
	if _, ok := tt.Find("Progress"); !ok {
		t.Fatal("playback controls hid while the pointer was over them")
	}
	if err := tt.Click("Stage Language"); err != nil {
		t.Fatal(err)
	}
	tt.MoveTo(ui.Point{X: 500, Y: 300})
	tt.Advance(4 * time.Second)
	if _, ok := tt.Find("Original Lyrics"); !ok {
		t.Fatal("the language menu closed while its controls were idle")
	}
	if _, ok := tt.Find("Progress"); !ok {
		t.Fatal("an open language menu lost its controls")
	}
	tt.Key(0, ui.KeyEscape)
	tt.MoveTo(ui.Point{X: 510, Y: 305})
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("Playback speed"); err != nil {
		t.Fatal(err)
	}
	tt.MoveTo(ui.Point{X: 500, Y: 300})
	tt.Advance(4 * time.Second)
	if _, ok := tt.Find("Progress"); !ok {
		t.Fatal("an open playback popover lost its controls")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(3 * time.Second)
	if _, ok := tt.Find("Progress"); ok {
		t.Fatal("controls stayed visible after the popover closed")
	}
	settled(tt)
	if tt.FrameRequested() {
		t.Fatal("hidden, paused stage kept asking for frames")
	}
	tt.MoveTo(ui.Point{X: 530, Y: 315})
	tt.Advance(250 * time.Millisecond)
	if err := tt.Click("Enter Full Screen"); err != nil || !a.stageControls.fullScreen {
		t.Fatalf("full-screen button did not enter full screen: %v", err)
	}
}

// 全屏后顶部菜单贴屏幕边缘，恢复窗口时回到标题栏下方。
func TestStageFullscreenToolbarFollowsWindowFrame(t *testing.T) {
	a, _ := stagePreviewSong()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.MoveTo(ui.Point{X: 500, Y: 300})
	settled(tt)
	windowed, ok := tt.Find("Stage Style")
	if !ok || windowed.Y < topBarHeight {
		t.Fatalf("windowed stage controls overlap the title-bar drag area: %+v", windowed)
	}
	a.setStageFullScreen(true)
	tt.Frame()
	fullScreen, ok := tt.Find("Stage Style")
	if !ok || fullScreen.Y >= windowed.Y {
		t.Fatalf("full-screen controls kept the windowed top offset: windowed %+v fullscreen %+v", windowed, fullScreen)
	}
	a.setStageFullScreen(false)
	tt.Frame()
	restored, ok := tt.Find("Stage Style")
	if !ok || restored.Y != windowed.Y {
		t.Fatalf("restored stage controls moved: windowed %+v restored %+v", windowed, restored)
	}
}

// Escape 先收面板，再退全屏，最后收播放页，F11 在普通窗口中可反复使用。
func TestStageFullscreenEscapeOrder(t *testing.T) {
	a, _ := stagePreviewSong()
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	tt.Key(0, ui.KeyF11)
	if !a.stageControls.fullScreen {
		t.Fatal("F11 did not enter full screen")
	}
	tt.Advance(3 * time.Second)
	if _, ok := tt.Find("Progress"); ok {
		t.Fatal("full screen kept idle controls visible")
	}
	a.stagePanelOpen.Set(true)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if a.stagePanelOpen.Get() || !a.stageControls.fullScreen || !a.nowPlaying.Get() {
		t.Fatal("Escape did not close just the style panel")
	}
	tt.Key(0, ui.KeyEscape)
	if a.stageControls.fullScreen || !a.nowPlaying.Get() {
		t.Fatal("Escape did not exit just full screen")
	}
	tt.Key(0, ui.KeyF11)
	tt.Key(0, ui.KeyF11)
	if a.stageControls.fullScreen || !a.nowPlaying.Get() {
		t.Fatal("F11 did not toggle back to windowed playback")
	}
	tt.Key(0, ui.KeyEscape)
	if a.nowPlaying.Get() {
		t.Fatal("Escape in the normal window did not close Now Playing")
	}
}

// 拖动离开进度条时继续显示播控，松开才定位，随后可以正常自动收起。
func TestStageControlsStayDuringSeek(t *testing.T) {
	a, _ := stagePreviewSong()
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()
	a.pl.Seek(2 * time.Second)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.MoveTo(ui.Point{X: 500, Y: 300})
	settled(tt)
	bar, ok := tt.Find("Progress")
	if !ok {
		t.Fatal("stage progress bar did not appear")
	}
	y := bar.Y + bar.H/2
	x := bar.X + bar.W*0.6
	tt.Press(ui.Point{X: bar.X + bar.W*0.25, Y: y}, 0)
	tt.MoveTo(ui.Point{X: x, Y: y - 160})
	tt.Advance(4 * time.Second)
	if _, ok := tt.Find("Progress"); !ok {
		t.Fatal("progress bar hid while dragging outside its bounds")
	}
	if a.pl.Position() > 3*time.Second {
		t.Fatal("dragging sought before releasing the pointer")
	}
	tt.Release(ui.Point{X: x, Y: y - 160})
	tt.Frame()
	if position := a.pl.Position(); position < 24*time.Second || position > 27*time.Second {
		t.Fatalf("releasing the stage progress bar did not seek to 60%%: %s", position)
	}
	tt.Advance(3 * time.Second)
	if _, ok := tt.Find("Progress"); ok {
		t.Fatal("controls did not hide after seeking away from the controls")
	}
}

// 导出铺满窗口时的律动：静止画面与鼠标唤出的上下浮层。
func TestStageControlsFrames(t *testing.T) {
	dir := framesDir(t)
	previous := i18n.Language()
	i18n.SetLanguage(i18n.Chinese)
	t.Cleanup(func() { i18n.SetLanguage(previous) })
	a, _ := stagePreviewSong()
	a.pl.Seek(15900 * time.Millisecond)
	a.webStageTheme(stageWebKey{light: true}, songStagePalette{})
	a.stageWeb.open, a.stageWeb.ready, a.stageWeb.presented, a.stageWeb.ink = true, true, true, a.stagePalette.ink
	tt := ui.NewTesterWith(a.view, 1166, 756, ui.TesterOptions{Dark: false})
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.MoveTo(ui.Point{X: 580, Y: 300})
	settled(tt)
	tt.Advance(3 * time.Second)
	tt.Frame()
	saveFrame(t, dir, "stage-controls-hidden.png", tt.Image())
	tt.MoveTo(ui.Point{X: 590, Y: 310})
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	saveFrame(t, dir, "stage-controls-shown.png", tt.Image())
	a.setStageFullScreen(true)
	tt.Frame()
	saveFrame(t, dir, "stage-controls-fullscreen.png", tt.Image())
}
