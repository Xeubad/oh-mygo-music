package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// bitmap returns the cover of art, nil while it loads.
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artIn 只对稍后加载的封面淡入，缓存命中时直接显示，避免重开页面闪烁。
func artIn(bmp func() *ui.Bitmap) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if bmp() != nil {
			return 1
		}
		return 0
	}, artFade)
}

// artImage fills its parent, following the loaded bitmap and optional fade.
func artImage(bmp func() *ui.Bitmap, radius float32, in *ui.Animated) {
	ui.Show(func() bool { return bmp() != nil }, func() {
		img := ui.Image(func() ui.ImageSource { return bmp() }).Fit(ui.Cover).Style(
			style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
			style.Radius(radius),
		)
		if in != nil {
			img.Style(ui.LiveOpacity(in))
		}
	})
}
