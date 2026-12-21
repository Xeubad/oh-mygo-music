package app

import (
	"log"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/resources"
)

const productName = "Oh MyGo Music"

// 只为大标题注册一次，系统不支持这个字体时仍能正常显示歌名。
const titleFont = "Source Han Serif CN SemiBold"

// 随播放器分发的图标只解码一次，侧栏和插件管理页共用。
var sourceMarks = make(map[string]*ui.Bitmap)

func init() {
	if err := ui.RegisterFont(resources.TitleFont, titleFont); err != nil {
		log.Printf("register title font: %v", err)
	}
	for id, data := range map[string][]byte{
		"apple-music":  resources.AppleMusicIcon,
		"fanqie-novel": resources.FanqieNovelIcon,
		"netease":      resources.NetEaseMusicIcon,
		"qishui":       resources.QishuiMusicIcon,
		"bilibili":     resources.BilibiliIcon,
	} {
		mark, err := ui.DecodeBitmap(data)
		if err != nil {
			log.Printf("decode %s icon: %v", id, err)
			continue
		}
		sourceMarks[id] = mark
	}
}

func sourceMarkFor(lib *library) *ui.Bitmap {
	if lib == nil {
		return nil
	}
	if mark := sourceMarks[lib.id]; mark != nil {
		return mark
	}
	id := strings.ToLower(strings.TrimSpace(lib.id))
	name := strings.ToLower(strings.TrimSpace(lib.name()))
	switch {
	case strings.Contains(id, "netease") || strings.Contains(name, "netease") || strings.Contains(name, string([]rune{0x7f51, 0x6613, 0x4e91})):
		return sourceMarks["netease"]
	case strings.Contains(id, "qishui") || strings.Contains(id, "soda") || strings.Contains(name, "qishui") || strings.Contains(name, "soda") || strings.Contains(name, string([]rune{0x6c7d, 0x6c34})):
		return sourceMarks["qishui"]
	case strings.Contains(id, "bilibili") || strings.Contains(id, "bili") || strings.Contains(name, "bilibili") || strings.Contains(name, string([]rune{0x54d4, 0x54e9, 0x54d4, 0x54e9})) || strings.Contains(name, string([]rune{0x42, 0x7ad9})):
		return sourceMarks["bilibili"]
	}
	return nil
}

var brandMark = func() *ui.Bitmap {
	bitmap, err := ui.DecodeBitmap(resources.Icon)
	if err != nil {
		panic("decode app icon: " + err.Error())
	}
	return bitmap
}()

func (a *app) sidebarBrand() {
	size := ui.Current().Size()
	ui.Row().Key("brand").Style(s.Height(44), s.NoShrink(true), s.Padding(0, 6), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Image(brandMark).Style(s.Width(28), s.Height(28), s.Radius(6), s.NoShrink(true))
		ui.Text(productName).Style(s.FontSize(func() float32 {
			if a.inSettings() || navWidth(size.Get().Width) < 210 {
				return 15
			}
			return 18
		}), s.FontWeight(700), s.LetterSpacing(-0.4), s.TextColor(a.pal.text), s.SingleLine(true))
	})
}
