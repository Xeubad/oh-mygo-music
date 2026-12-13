package app

import (
	"log"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/resources"
)

const productName = "Oh MyGo Music"

// 只为大标题注册一次，系统不支持这个字体时仍能正常显示歌名。
const titleFont = "Source Han Serif CN SemiBold"

func init() {
	if err := ui.RegisterFont(resources.TitleFont, titleFont); err != nil {
		log.Printf("register title font: %v", err)
	}
}

var brandMark = func() *ui.Bitmap {
	bitmap, err := ui.DecodeBitmap(resources.Icon)
	if err != nil {
		panic("decode app icon: " + err.Error())
	}
	return bitmap
}()

func (a *app) sidebarBrand() {
	ui.Row().Key("brand").Style(s.Height(44), s.NoShrink(true), s.Padding(0, 10), s.Gap(9), s.Align(s.Center)).Children(func() {
		ui.Image(brandMark).Style(s.Width(26), s.Height(26), s.Radius(6), s.NoShrink(true))
		ui.Text(productName).Style(s.FontSize(15), s.FontWeight(750), s.LetterSpacing(-0.35), s.TextColor(a.pal.text), s.SingleLine(true))
	})
}
