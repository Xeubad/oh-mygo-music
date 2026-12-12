package app

import "github.com/egoist/mygo/ui"

// ensureSignal 将惰性创建的信号写回字段，保证后续读写共用同一状态。
func ensureSignal[T comparable](sig **ui.Signal[T]) *ui.Signal[T] {
	if *sig == nil {
		var zero T
		*sig = ui.NewSignal(zero)
	}
	return *sig
}

// 直接在输入事件内写回草稿，保证同一轮回车提交也能读到最后一个字。
func draftInput(value *string) *ui.TextInputElement {
	sig := ui.NewSignal(*value)
	return ui.TextInput(sig).OnChange(func() { *value = sig.Peek() })
}

func draftInputBase(value *string) *ui.TextInputElement {
	sig := ui.NewSignal(*value)
	return ui.TextInputBase(sig).OnChange(func() { *value = sig.Peek() })
}
