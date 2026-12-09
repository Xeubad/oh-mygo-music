//go:build windows

package stagevideo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// TestMain 启动真实的 MyGo 消息循环；只有需要 WebView 的验收测试才走这条路，
// 普通单元测试在 MYGO_E2E 未设置时照常直接运行。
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

// screencast 送来的帧要能被采样器切成固定帧率，这是导出链路的第一段。
// 需要真实 WebView，只在 MYGO_E2E=1 且 MM_STAGEVIDEO_FRAMES 指定目录时运行。
func TestScreencastFeedsSampler(t *testing.T) {
	dir := os.Getenv("MM_STAGEVIDEO_FRAMES")
	if os.Getenv("MYGO_E2E") == "" || dir == "" {
		t.Skip("set MYGO_E2E=1 and MM_STAGEVIDEO_FRAMES to run the screencast test")
	}
	w := mygo.NewWindow(mygo.WindowOptions{Hidden: true, UseContentSize: true, Width: 640, Height: 360})
	defer w.Destroy()
	w.Page().LoadHTML(`<body style="margin:0;background:#111"><canvas id=c width=640 height=360></canvas><script>
const c=document.getElementById('c').getContext('2d');let i=0;
function f(){i++;c.fillStyle='hsl('+(i*5%360)+',80%,40%)';c.fillRect(0,0,640,360);c.fillStyle='#fff';c.font='48px sans-serif';c.fillText('frame '+i,40,180);requestAnimationFrame(f)}f();
</script></body>`, "")
	time.Sleep(2 * time.Second)

	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	frames := 0
	s := NewSampler(30, 2*time.Second, func(data []byte) error {
		frames++
		return os.WriteFile(filepath.Join(dir, fmt.Sprintf("%03d.jpg", frames)), data, 0o644)
	})
	if err := w.StartScreencast(85, 640, 360, func(data []byte) {
		s.Push(data, 0)
	}); err != nil {
		t.Fatal(err)
	}
	written, err := s.Run(context.Background())
	w.StopScreencast()
	if err != nil {
		t.Fatal(err)
	}
	if written != 60 || frames != 60 {
		t.Fatalf("wrote %d frames (%d files), want 60", written, frames)
	}
	first := filepath.Join(dir, "001.jpg")
	st, err := os.Stat(first)
	if err != nil || st.Size() < 1024 {
		t.Fatalf("first frame %s: %v, size %d", first, err, st.Size())
	}
	t.Logf("wrote %d frames to %s", frames, dir)
}
