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
