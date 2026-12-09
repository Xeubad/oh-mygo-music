package app

import "github.com/egoist/mygo/ui"

// stageLoading 盖住网页舞台创建和首帧呈现之间的空隙。WebView 是独立原生
// 子视图，布局、字体或显卡初始化时会把下面的浏览页和半成品逐帧露出来。
func (a *app) stageLoading(c *ui.Context) {
	s := &a.stageWeb
	if !a.nowPlaying || a.npPane != paneStage || a.pl.Current() == nil || !s.open || s.presented || s.failed {
		return
	}
	ink := a.stagePalette.ink
	bg, fg, muted := a.pal.bg, a.pal.text, a.pal.muted
	if ink.bg.A != 0 {
		bg, fg, muted = ink.bg, ink.primary, ink.secondary
	}
	tr := a.pl.Current()
	loading := T("Preparing lyric stage…")
	ui.Box(c.Key("stage-loading")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(bg).TextColor(fg).
		Label(loading).Children(func() {
		if !a.stageControls.fullScreen {
			ui.Box(c.Key("stage-loading-drag")).Absolute().Top(0).Left(0).Right(0).Height(topBar(c)).DragWindow()
		}
		ui.Column(c.Key("stage-loading-content")).Fill().Center().Gap(14).Padding(32).Children(func() {
			if art := a.npArt; art != nil && !art.failed && art.bmp != nil {
				ui.Image(c.Key("stage-loading-cover"), art.bmp).Size(88, 88).Fit(ui.Cover).Radius(18).
					Label(T("Album Cover"))
				ui.Text(c, tr.Name).FontSize(22).FontWeight(700).TextAlign(ui.Center).MaxWidth(560)
				ui.Text(c, tr.ArtistNames()).FontSize(13).TextColor(muted).TextAlign(ui.Center).MaxWidth(560)
			}
			ui.Row(c.Key("stage-loading-progress")).AlignItems(ui.Center).Gap(9).Children(func() {
				// 等待通常只有一两帧，用静态色点说明状态，避免再开一条动画刷新链。
				ui.Box(c).Size(6, 6).Radius(3).Background(ink.accent)
				ui.Text(c, loading).FontSize(13.5).TextColor(muted)
			})
		})
	})
}
