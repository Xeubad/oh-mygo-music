//go:build windows

package upload

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// TestMain 只在 MYGO_E2E 设置时启动真实消息循环；其余单元测试照常直接运行。
func TestMain(m *testing.M) {
	if os.Getenv("MYGO_E2E") == "" {
		os.Exit(m.Run())
	}
	code := 1
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		go func() {
			code = m.Run()
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}

// 隐藏窗口能把本地文件塞进网页的文件框并触发 change，这是投稿自动化的第一步。
// 需要真实 WebView，只在 MYGO_E2E=1 时运行。
func TestSetFileInputFiles(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the file input test")
	}
	file := filepath.Join(t.TempDir(), "sample.mp4")
	if err := os.WriteFile(file, []byte("not a real video"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, UseContentSize: true, Width: 480, Height: 320})
	defer w.Destroy()
	w.Page().LoadHTML(`<input id=f type=file accept="video/*"><script>
window.changes = 0;
document.getElementById('f').addEventListener('change', () => { window.changes++ });
</script>`, "")
	// 多个 WebView 连续创建时浏览器进程可能重启，等本次 HTML 里的监听器实际装好。
	if err := waitJS(t.Context(), w, `window.changes === 0 && !!document.getElementById('f')`, 25*time.Second); err != nil {
		t.Fatalf("page did not load: %v", err)
	}

	if err := handoffFile(t.Context(), w, w.SetFileInputFiles, "#f", file); err != nil {
		t.Fatal(err)
	}
	if name, err := w.Page().Eval(`document.getElementById('f').files[0].name`); err != nil || name != "sample.mp4" {
		t.Fatalf("file name = %v, %v", name, err)
	}
	if changes, err := w.Page().Eval(`window.changes`); err != nil || changes != float64(1) {
		t.Fatalf("change events = %v, %v", changes, err)
	}
}

// 回归：网页在交接文件期间关闭，即使浏览器不再回调也要释放队列，迟到的回调不能卡住主线程。
func TestFileHandoffClosed(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to run the hidden WebView test")
	}
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, Width: 480, Height: 320})
	defer w.Destroy()
	var late func(error)
	send := func(_ string, _ []string, done func(error)) error {
		late = done
		w.Destroy()
		return nil
	}
	if err := handoffFile(t.Context(), w, send, "#f", "sample.mp4"); err != ErrWindowClosed || late == nil {
		t.Fatalf("close during handoff: %v", err)
	}
	late(nil)
	if err := handoffFile(t.Context(), w, send, "#f", "sample.mp4"); err != ErrWindowClosed {
		t.Fatalf("closed window: %v", err)
	}
}
