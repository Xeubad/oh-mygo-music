package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 惰性创建的弹窗状态必须写回字段，后续读写才能操作同一个信号。
func TestEnsureSignalPersistsState(t *testing.T) {
	var open *ui.Signal[bool]
	first := ensureSignal(&open)
	first.Set(true)
	if open != first || ensureSignal(&open) != first || !ensureSignal(&open).Peek() {
		t.Fatal("惰性创建的信号没有保留状态或身份")
	}
	ensureSignal(&open).Set(false)
	if first.Peek() {
		t.Fatal("关闭弹窗没有更新原信号")
	}
}

// 重置弹窗业务数据时保留信号，关闭后仍能重新挂载。
func TestEnsureSignalKeepsDialogAcrossStateReset(t *testing.T) {
	type dialogState struct {
		open *ui.Signal[bool]
		name string
	}
	var state dialogState
	tt := ui.NewTester(func() {
		ui.DialogBase(ensureSignal(&state.open), func(_, panel ui.Element) {
			panel.Label(state.name)
		})
	}, 200, 80)
	tt.Frame()
	open := ensureSignal(&state.open)
	state = dialogState{open: open, name: "first"}
	open.Set(true)
	tt.Frame()
	if _, ok := tt.Find("first"); !ok {
		t.Fatal("初次打开未显示弹窗")
	}
	tt.Key(0, ui.KeyEscape)
	if open.Peek() {
		t.Fatal("Escape 未关闭弹窗")
	}
	state = dialogState{open: open, name: "second"}
	open.Set(true)
	tt.Frame()
	if _, ok := tt.Find("second"); !ok {
		t.Fatal("重置数据后无法重新打开弹窗")
	}
}
