package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 加载结果必须通知所有已挂载的封面，并从占位淡入，不能依赖整个页面重建。
func TestArtworkNotifiesAndFades(t *testing.T) {
	var data bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data.Bytes())
	}))
	defer srv.Close()
	posts := make(chan func(), 4)
	cache := newArtCache(func(fn func()) { posts <- fn })
	var fades [2]*ui.Animated
	builds := 0
	tt := ui.NewTester(func() {
		builds++
		ui.Row().Children(func() {
			for i := range fades {
				bmp := ui.NewMemo(func() *ui.Bitmap { return bitmap(cache.watch(srv.URL, false)) })
				fades[i] = artIn(bmp.Get)
				ui.Box().Style(style.Width(32), style.Height(32), style.Background(style.Hex("#000000"))).Children(func() {
					artImage(bmp.Get, 0, fades[i])
				})
			}
		})
	}, 64, 32)
	for _, fade := range fades {
		if fade.Peek() != 0 {
			t.Fatal("加载中就显示了封面")
		}
	}
	select {
	case fn := <-posts:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("封面没有提交加载结果")
	}
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	for _, fade := range fades {
		if k := fade.Peek(); k <= 0 || k >= 1 {
			t.Fatalf("封面没有淡入，进度 = %v", k)
		}
	}
	tt.Advance(time.Second)
	for _, fade := range fades {
		if fade.Peek() != 1 {
			t.Fatal("淡入没有结束")
		}
	}
	if builds != 1 || len(cache.waiting) != 0 || tt.FrameRequested() {
		t.Fatalf("加载后 builds=%d，waiting=%d，frame=%v", builds, len(cache.waiting), tt.FrameRequested())
	}
	// 检查绘制覆盖，避免只改了动画值却没有把位图真正挂进视图。
	for _, x := range []int{16, 48} {
		if got := tt.Image().RGBAAt(x, 16); got.R < 240 || got.G < 240 || got.B < 240 {
			t.Fatalf("封面没有覆盖占位，pixel=%v", got)
		}
	}
	if writes := tt.OwnedWrites(); len(writes) != 0 {
		t.Fatalf("封面计算期间写了信号：%v", writes)
	}
}

// 缓存命中应直接显示，重新挂载不能再从透明开始。
func TestArtworkCacheHitSkipsFade(t *testing.T) {
	cache := newArtCache(func(func()) { t.Fatal("缓存命中仍发起加载") })
	bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 8, 8)))
	cache.add("cached", &artwork{bmp: bmp})
	shown := ui.NewSignal(true)
	var fade *ui.Animated
	tt := ui.NewTester(func() {
		ui.Show(shown, func() {
			cover := ui.NewMemo(func() *ui.Bitmap { return bitmap(cache.watch("cached", false)) })
			fade = artIn(cover.Get)
			ui.Box().Style(style.Width(32), style.Height(32)).Children(func() { artImage(cover.Get, 0, fade) })
		})
	}, 32, 32)
	if fade.Peek() != 1 {
		t.Fatal("缓存命中仍从透明开始")
	}
	shown.Set(false)
	tt.Frame()
	shown.Set(true)
	tt.Frame()
	if fade.Peek() != 1 || tt.FrameRequested() {
		t.Fatal("重新挂载时重播了淡入")
	}
}

// 加载失败也要完成通知并保留占位，不能遗留永久等待或持续排帧。
func TestArtworkFailureKeepsPlaceholder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "missing", http.StatusNotFound)
	}))
	defer srv.Close()
	posts := make(chan func(), 4)
	cache := newArtCache(func(fn func()) { posts <- fn })
	var fade *ui.Animated
	var result *ui.Memo[*artwork]
	tt := ui.NewTester(func() {
		result = ui.NewMemo(func() *artwork { return cache.watch(srv.URL, false) })
		bmp := ui.NewMemo(func() *ui.Bitmap { return bitmap(result.Get()) })
		fade = artIn(bmp.Get)
		ui.Box().Style(style.Width(32), style.Height(32), style.Background(style.Hex("#000000"))).Children(func() {
			artImage(bmp.Get, 0, fade)
		})
	}, 32, 32)
	select {
	case fn := <-posts:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("失败结果没有提交")
	}
	tt.Frame()
	tt.Advance(time.Second)
	if art := result.Peek(); art == nil || !art.failed {
		t.Fatal("失败结果没有通知订阅者")
	}
	if fade.Peek() != 0 || len(cache.waiting) != 0 || tt.FrameRequested() {
		t.Fatalf("失败后 fade=%v，waiting=%d，frame=%v", fade.Peek(), len(cache.waiting), tt.FrameRequested())
	}
	if got := tt.Image().RGBAAt(16, 16); got.R != 0 || got.G != 0 || got.B != 0 {
		t.Fatalf("失败后丢失了占位，pixel=%v", got)
	}
}
