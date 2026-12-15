package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 点底栏打开待播时，检查右栏自身的位移，避免把歌词跟随请求的帧误当成入场动画。
func TestPaneEntranceSettles(t *testing.T) {
	a, tester, _ := playingApp()
	a.nowPlaying.Set(true)
	a.npPane.Set(paneLyrics)
	settled(tester)

	if err := tester.Click("Queue"); err != nil {
		t.Fatal(err)
	}
	first, ok := tester.Find("Close Queue")
	if !ok || !tester.FrameRequested() {
		t.Fatal("queue drawer did not start its entrance")
	}
	settled(tester)
	if last, ok := tester.Find("Close Queue"); !ok || last.X >= first.X {
		t.Fatal("queue drawer did not slide in from the right")
	}
	if tester.FrameRequested() {
		t.Fatal("the pane entrance kept asking for frames after it ended")
	}
}

// 减少动效时窗格直接到位：切过去的第一帧就是最终画面。
func TestPaneSwitchUnderReduceMotionShowsItsResultAtOnce(t *testing.T) {
	a, tester, _ := playingApp()
	a.nowPlaying.Set(true)
	a.npPane.Set(paneLyrics)
	tester.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tester)

	if err := tester.Click("Queue"); err != nil {
		t.Fatal(err)
	}
	first := cloneRGBA(tester.Image())
	settled(tester)
	bounds := first.Bounds()
	// 底栏按钮有独立的按下反馈，只对比播放正文和右栏。
	body := ui.Rect{W: float32(bounds.Dx()), H: float32(bounds.Dy()) - playerBarHeight}
	if imagesDifferWithin(first, tester.Image(), body) {
		t.Fatal("reduce motion still eased the pane into place")
	}
}

// 指针进出曲目行时颜色与姿态渐变，指针离开后回到静止。
func TestSelectionFeedbackSettles(t *testing.T) {
	a, tracks := navigationApp()
	tester := ui.NewTester(a.view, 1200, 800)
	settled(tester)

	row, ok := tester.Find(tracks[0].Name)
	if !ok {
		t.Fatal("the first track is not on screen")
	}
	tester.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
	tester.Frame()
	mid := cloneRGBA(tester.Image())
	tester.Advance(60 * time.Millisecond)
	tester.Frame()
	if !imagesDifferWithin(mid, tester.Image(), row) {
		t.Fatal("hovering a track row changed nothing")
	}
	tester.MoveTo(ui.Point{X: 4, Y: 4})
	settled(tester)
	if tester.FrameRequested() {
		t.Fatal("the row kept asking for frames after the pointer left")
	}
}
