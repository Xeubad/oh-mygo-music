package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// watchTimer 将状态变化和到期回调合并为一条链；返回非正间隔即停止。
// 依赖变化或组件卸载会取消旧预约，到期信号只刷新读取它的绑定。
func watchTimer[K comparable](read func() K, run func(K) time.Duration) *ui.Signal[int] {
	c := ui.Current()
	tick := ui.NewSignal(0)
	type input struct {
		key  K
		tick int
	}
	ui.Watch(func() input { return input{read(), tick.Get()} }, func(in, _ input) {
		if wait := run(in.key); wait > 0 {
			cancel := c.After(wait, func() { tick.Update(func(v int) int { return v + 1 }) })
			ui.OnCleanup(cancel)
		}
	})
	return tick
}
