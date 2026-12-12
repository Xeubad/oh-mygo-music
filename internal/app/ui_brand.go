package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/resources"
)

var brandMark = func() *ui.Bitmap {
	bitmap, err := ui.DecodeBitmap(resources.Icon)
	if err != nil {
		panic("decode app icon: " + err.Error())
	}
	return bitmap
}()

func (a *app) sidebarBrand() {
	ui.Row().Key("brand").Style(s.Height(44), s.NoShrink(true), s.Padding(0, 6), s.Gap(9), s.Align(s.Center), s.Margin(0, 0, 8, 0)).Children(func() {
		ui.Image(brandMark).Style(s.Width(30), s.Height(30), s.Radius(6), s.NoShrink(true))
		ui.Text("Oh MyGo Music").Style(s.FontSize(18.5), s.FontWeight(800), s.LetterSpacing(-0.55), s.TextColor(a.pal.text), s.SingleLine(true))
	})
}
