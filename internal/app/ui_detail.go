package app

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 缺页或缺少单曲时长时，不把部分时长当作作品总时长。
func detailDuration(count int, tracks []music.Track) string {
	if count != len(tracks) || count == 0 {
		return ""
	}
	var total time.Duration
	for _, tr := range tracks {
		if tr.Length() <= 0 {
			return ""
		}
		total += tr.Length()
	}
	return formatListenDuration(total.Milliseconds())
}

func (a *app) splitDetail() bool {
	size := ui.Current().Size().Get()
	if size.Width-sidebarWidth < 960 || size.Height < 700 {
		return false
	}
	switch a.route.page {
	case pagePlaylist:
		pl := a.playlists[a.route.id]
		return pl != nil && pl.ImageURL != "" && len(pl.Tracks) > 0
	case pageAlbum:
		d := a.albums[a.route.id]
		return d != nil && d.album != nil && d.album.Album.ImageURL != "" && len(d.album.Tracks) > 0
	}
	return false
}

// 只在跨过分栏边界时重建列表，搜索框和虚拟行仍由右栏管理。
func (a *app) detailPage(panel func(), content func(bool)) {
	ui.DynamicOn(a.splitDetail, func(split bool) {
		ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
			if split {
				panel()
			}
			ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { content(split) })
		})
	})
}

func (a *app) detailColor(url string) func() style.Color {
	p := a.pal
	return func() style.Color {
		if url == "" || !a.settings.CoverBackdrop {
			return p.subtle
		}
		art := a.art.watch(sized(url, 600), false)
		if art == nil || art.failed {
			return p.hover.Over(p.bg)
		}
		if p.dark {
			return p.bg.Mix(art.tint, 0.38)
		}
		return p.bg.Mix(art.tint, 0.28)
	}
}

func (a *app) detailPanel(url, kind, title string, info, actions func()) {
	top, bottom := a.insets()
	width := func() float32 {
		size := ui.Current().Size().Get()
		return min(340, (size.Width-sidebarWidth)*0.31, size.Height-426)
	}
	ui.Column().Style(style.Width(width), style.NoShrink(true), style.Margin(top+pageGap, 0, bottom+pageGap, pagePad), style.Radius(24), style.Background(a.detailColor(url))).Children(func() {
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(18)).Children(func() {
			ui.Box().Style(style.AspectRatio(1), style.Radius(14), style.Shadow(style.BoxShadow{Y: 8, Blur: 22, Spread: -6, Color: a.pal.cardShade})).Children(func() {
				a.coverFill(url, 600, 14)
			})
			ui.Text(kind).Style(style.Margin(20, 0, 4, 0), style.FontSize(12), style.FontWeight(600), style.SingleLine(true))
			ui.Text(title).Style(style.Font(titleFont), style.FontSize(29), style.FontWeight(700), style.LetterSpacing(-0.6), style.LineHeight(1.15), style.MaxLines(2)).Tooltip(title)
			ui.Column().Style(style.Margin(12, 0, 0, 0), style.Gap(9), style.FontSize(13)).Children(info)
		})
		ui.Row().Style(style.NoShrink(true), style.Wrap(true), style.Align(style.Center), style.Padding(0, 16, 16, 16), style.Gap(4)).Children(actions)
	})
}
