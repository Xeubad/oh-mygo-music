package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 换候选重新等待停留时间，预览只更新帧信号，播到末帧后停止预约。
func TestStagePreviewTimerDwellAndReplacement(t *testing.T) {
	hovered, focused := ui.NewSignal(""), ui.NewSignal("")
	keyboard := ui.NewSignal(false)
	var motion stagePreviewMotion
	builds, updates := 0, 0
	tt := ui.NewTester(func() {
		builds++
		frame := watchStagePreview(&motion, keyboard, hovered, focused)
		ui.Watch(frame.Get, func(stagePreviewMotion, stagePreviewMotion) { updates++ })
	}, 200, 80)
	tt.Frame()
	hovered.Set("fume")
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	hovered.Set("monet")
	tt.Frame()
	tt.Advance(160 * time.Millisecond)
	if motion.candidate != "monet" || motion.strip != nil {
		t.Fatalf("旧预约抢先启动了新候选：%+v", motion)
	}
	tt.Advance(200 * time.Millisecond)
	if motion.strip == nil || motion.src.Y <= 0 {
		t.Fatalf("新候选到期后未推进：%+v", motion)
	}
	tt.Advance(10 * time.Second)
	_, h := motion.strip.Size()
	if motion.src.Y != float32(h-stagePreviewTileH) {
		t.Fatalf("未停在末帧：%+v", motion.src)
	}
	before := updates
	tt.Advance(time.Second)
	if updates != before || builds != 1 {
		t.Fatalf("末帧后仍更新或重建：updates=%d/%d，builds=%d", updates, before, builds)
	}
	if writes := tt.OwnedWrites(); len(writes) != 0 {
		t.Fatalf("构建或计算阶段写入信号：%v", writes)
	}
}

// 键盘焦点可接管悬停候选；窗口隐藏和减少动态效果会立即停播并取消预约。
func TestStagePreviewTimerInputAndVisibility(t *testing.T) {
	hovered, focused := ui.NewSignal("fume"), ui.NewSignal("monet")
	keyboard := ui.NewSignal(false)
	var motion stagePreviewMotion
	updates := 0
	tt := ui.NewTester(func() {
		frame := watchStagePreview(&motion, keyboard, hovered, focused)
		ui.Watch(frame.Get, func(stagePreviewMotion, stagePreviewMotion) { updates++ })
	}, 200, 80)
	tt.Frame()
	tt.Advance(stagePreviewDelay + 200*time.Millisecond)
	if motion.candidate != "fume" || motion.strip == nil {
		t.Fatalf("悬停未启动：%+v", motion)
	}
	keyboard.Set(true)
	tt.Frame()
	if motion.candidate != "monet" || motion.strip != nil {
		t.Fatalf("键盘没有重新等待候选：%+v", motion)
	}
	tt.Advance(stagePreviewDelay + 200*time.Millisecond)
	if motion.strip == nil {
		t.Fatal("焦点候选未启动")
	}
	tt.SetWindowHidden(true)
	before := updates
	tt.Advance(time.Second)
	if motion.candidate != "" || motion.strip != nil || updates != before {
		t.Fatalf("隐藏后仍在播放：%+v，updates=%d/%d", motion, updates, before)
	}
	tt.SetWindowHidden(false)
	tt.Advance(stagePreviewDelay + 200*time.Millisecond)
	if motion.candidate != "monet" || motion.strip == nil {
		t.Fatal("重新显示后未恢复焦点候选")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	before = updates
	tt.Advance(time.Second)
	if motion.candidate != "" || motion.strip != nil || updates != before {
		t.Fatalf("减少动态效果后仍在播放：%+v", motion)
	}
	tt.SetPreferences(ui.Preferences{})
	keyboard.Set(false)
	tt.Advance(stagePreviewDelay + 200*time.Millisecond)
	if motion.candidate != "fume" || motion.strip == nil {
		t.Fatal("鼠标未接回候选")
	}
	hovered.Set("")
	tt.Frame()
	before = updates
	tt.Advance(time.Second)
	if motion.strip != nil || updates != before {
		t.Fatal("移出候选后仍在播放")
	}
}

// 弹层从关闭状态也能打开，Escape 卸载时清除预览，重开不能复用旧预约。
func TestStagePreviewTimerDialogCleanup(t *testing.T) {
	open := ui.NewSignal(false)
	hovered, focused := ui.NewSignal("mod:iron-time:iron-time"), ui.NewSignal("")
	keyboard := ui.NewSignal(false)
	var motion stagePreviewMotion
	updates := 0
	tt := ui.NewTester(func() {
		ui.DialogBase(open, func(_, panel ui.Element) {
			panel.Label("preview")
			frame := watchStagePreview(&motion, keyboard, hovered, focused)
			ui.Watch(frame.Get, func(stagePreviewMotion, stagePreviewMotion) { updates++ })
		})
	}, 200, 80)
	tt.Frame()
	open.Set(true)
	tt.Advance(stagePreviewDelay + 200*time.Millisecond)
	if motion.strip == nil {
		t.Fatal("模组候选未从关闭的弹层中启动")
	}
	tt.Key(0, ui.KeyEscape)
	if open.Peek() || motion != (stagePreviewMotion{}) {
		t.Fatalf("Escape 未关闭或释放预览：%+v", motion)
	}
	before := updates
	tt.Advance(time.Second)
	if updates != before {
		t.Fatal("卸载后旧预约仍在更新")
	}
	open.Set(true)
	tt.Frame()
	if motion.strip != nil {
		t.Fatal("重开弹层跳过停留时间")
	}
	tt.Advance(stagePreviewDelay + 200*time.Millisecond)
	if motion.strip == nil {
		t.Fatal("重开后预览未恢复")
	}
}

// 缺少预览素材时保留静图且停止计时，不能变成反复读盘的重试循环。
func TestStagePreviewTimerMissingAssetStops(t *testing.T) {
	hovered, focused := ui.NewSignal("missing-preview"), ui.NewSignal("")
	keyboard := ui.NewSignal(false)
	var motion stagePreviewMotion
	updates := 0
	tt := ui.NewTester(func() {
		frame := watchStagePreview(&motion, keyboard, hovered, focused)
		ui.Watch(frame.Get, func(stagePreviewMotion, stagePreviewMotion) { updates++ })
	}, 200, 80)
	tt.Frame()
	tt.Advance(stagePreviewDelay + time.Second)
	before := updates
	tt.Advance(time.Second)
	if motion.strip != nil || updates != before {
		t.Fatal("缺少素材时仍在轮询")
	}
}
