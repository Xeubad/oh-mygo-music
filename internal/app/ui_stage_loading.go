package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// stageLoading 盖住网页舞台创建和首帧呈现之间的空隙。WebView 是独立原生
// 子视图，布局、字体或显卡初始化时会把下面的浏览页和半成品逐帧露出来。
func (a *app) stageLoading() {
	s := &a.stageWeb
	a.webStageRev.Get() // 网页首帧和失败回调都能独立撤掉遮罩。
	if !a.nowPlaying.Get() || a.npPane.Get() != paneStage || a.pl.Current() == nil || a.stageWaveFallbackActive(a.pl.Current()) || !s.open || s.presented || s.failed {
		return
	}
	ink := a.stagePalette.ink
	bg, fg, muted := a.pal.bg, a.pal.text, a.pal.muted
	if ink.bg.A != 0 {
		bg, fg, muted = ink.bg, ink.primary, ink.secondary
	}
	tr := a.pl.Current()
	loading := T("Preparing lyric stage…")
	ui.Box().Key("stage-loading").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0), style.Background(bg), style.TextColor(fg)).
		Label(loading).Children(func() {
		if !a.stageControls.fullScreen {
			ui.Box().Key("stage-loading-drag").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(topBar())).DragWindow()
		}
		a.nowPlayingTools(tr, paneStage, false)
		ui.Column().Key("stage-loading-content").Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(14), style.Padding(32)).Children(func() {
			if art := a.npArt; art != nil && !art.failed && art.bmp != nil {
				ui.Image(art.bmp).Fit(ui.Cover).Key("stage-loading-cover").Style(style.Width(88), style.Height(88), style.Radius(18)).
					Label(T("Album Cover"))
				ui.Text(tr.Name).Style(style.FontSize(22), style.FontWeight(700), style.TextAlign(style.Center), style.MaxWidth(560))
				ui.Text(tr.ArtistNames()).Style(style.FontSize(13), style.TextColor(muted), style.TextAlign(style.Center), style.MaxWidth(560))
			}
			ui.Row().Key("stage-loading-progress").Style(style.Align(style.Center), style.Gap(9)).Children(func() {
				// 等待通常只有一两帧，用静态色点说明状态，避免再开一条动画刷新链。
				ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.Background(ink.accent))
				ui.Text(loading).Style(style.FontSize(13.5), style.TextColor(muted))
			})
		})
	})
}
