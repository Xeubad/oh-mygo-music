package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 定时刷新只改绑定值，停止状态不再预约，也不重建控件。
func TestWatchTimerUpdatesBindingsWithoutRebuilding(t *testing.T) {
	active := ui.NewSignal(false)
	value := ui.NewSignal(0)
	builds, runs := 0, 0
	tt := ui.NewTester(func() {
		builds++
		watchTimer(active.Get, func(on bool) time.Duration {
			runs++
			if !on {
				return 0
			}
			value.Set(value.Peek() + 1)
			return 200 * time.Millisecond
		})
		ui.Textf("%d", value)
	}, 200, 80)
	tt.Frame()
	active.Set(true)
	tt.Frame()
	if value.Peek() != 1 {
		t.Fatalf("启动后值 = %d，期望 1", value.Peek())
	}
	tt.Advance(150 * time.Millisecond)
	if value.Peek() != 1 {
		t.Fatal("未到期限就触发")
	}
	tt.Advance(40 * time.Millisecond)
	if value.Peek() != 2 {
		t.Fatalf("到期后值 = %d，期望 2", value.Peek())
	}
	active.Set(false)
	tt.Frame()
	before := runs
	tt.Advance(time.Second)
	if runs != before || value.Peek() != 2 || builds != 1 {
		t.Fatalf("停止后 runs=%d/%d，value=%d，builds=%d", runs, before, value.Peek(), builds)
	}
	if writes := tt.OwnedWrites(); len(writes) != 0 {
		t.Fatalf("不应在构建或计算阶段写信号：%v", writes)
	}
}

// 改变依赖后取消旧预约，不能让两个时钟并行推进。
func TestWatchTimerReplacesPendingDeadline(t *testing.T) {
	interval := ui.NewSignal(time.Second)
	runs := 0
	tt := ui.NewTester(func() {
		watchTimer(interval.Get, func(d time.Duration) time.Duration { runs++; return d })
	}, 200, 80)
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	interval.Set(2 * time.Second)
	tt.Frame()
	if runs != 2 {
		t.Fatalf("依赖改变后的调用次数 = %d", runs)
	}
	tt.Advance(time.Second)
	if runs != 2 {
		t.Fatal("被替换的预约仍然触发")
	}
	tt.Advance(time.Second)
	if runs != 3 {
		t.Fatalf("新预约触发后的调用次数 = %d", runs)
	}
}

// 组件卸载会取消时钟，重新挂载只保留一条预约链。
func TestWatchTimerStopsOnUnmount(t *testing.T) {
	shown := ui.NewSignal(true)
	runs := 0
	tt := ui.NewTester(func() {
		ui.Show(shown, func() {
			watchTimer(shown.Get, func(bool) time.Duration { runs++; return time.Second })
		})
	}, 200, 80)
	tt.Frame()
	shown.Set(false)
	tt.Frame()
	before := runs
	tt.Advance(200 * time.Millisecond)
	if runs != before {
		t.Fatal("卸载后时钟仍在运行")
	}
	shown.Set(true)
	tt.Frame()
	before = runs
	tt.Advance(time.Second)
	if runs != before+1 {
		t.Fatalf("重新挂载后触发 %d 次，期望 1 次", runs-before)
	}
}

// 到期才重建读它的区域，未到期限不重算。
func TestScheduleInRebuildsWhenDue(t *testing.T) {
	tick := ui.NewSignal(0)
	builds := 0
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			builds++
			tick.Get()
			scheduleIn(tick, 200*time.Millisecond)
		})
	}, 200, 80)
	tt.Frame()
	if builds != 1 {
		t.Fatalf("首帧构建 %d 次，期望 1 次", builds)
	}
	tt.Advance(150 * time.Millisecond)
	if builds != 1 {
		t.Fatalf("未到期限就重建：%d 次", builds)
	}
	tt.Advance(60 * time.Millisecond)
	if builds != 2 {
		t.Fatalf("到期后构建 %d 次，期望 2 次", builds)
	}
}
