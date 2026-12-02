package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// 播放和预览使用同一时刻的画面输入，预览无需改播放器或用户设置。
type stageFrame struct {
	style                               string
	lines                               []lyrics.Line
	current                             int
	pos                                 time.Duration
	w, h, motion                        float32
	accent                              ui.Color
	levels                              [player.Bands]float32
	ringEnergy                          float32 // 0 表示此处没有本地频谱
	hasLevels, sparks, preview, playing bool
	art                                 *artwork
	trackKey, rushBackground            string
	rushRhythm                          string
	seekRevision, playbackID            uint64
	spectrum                            bool
	// accel 由绘制回调写入本帧是否走硬件渲染器：波光据此决定请求节奏。
	accel *bool
	// 黑胶唱片的碟心与歌名行要用；其他样式不读。
	title, artist string
}

func (a *app) animationStyle(tr *music.Track) string {
	return a.stageDirector.style(a.settings, a.lyricKey(tr))
}

func (a *app) newStage(c *ui.Context, tr *music.Track, lines []lyrics.Line, art *artwork, style string, accent ui.Color) {
	w, h := c.Size()
	windowH := h
	pos := a.lyricPosition()
	// 频谱、年轮能量仍按声音采样时间读取，不能因调歌词而预读或回放音频特征。
	audioPos := a.pl.Position()
	current := lyrics.Index(lines, pos)
	var levels [player.Bands]float32
	var hasLevels bool
	if style == "rush" || style == "classic" {
		levels, hasLevels = a.pl.StageLevelsAt(audioPos)
	} else {
		levels, hasLevels = a.pl.Levels()
	}
	// 顶栏浮在舞台上面，单独留出安全区，避免滚动歌词挡住切换按钮。
	stage := ui.Box(c.Key("animated-stage")).Grow(1).Basis(0).MinHeight(0).Clip().Lang(lyrics.Lang(lines))
	if r := stage.LayoutBounds(); r.H > 0 && r.W == w {
		h = r.H
	} else {
		h = max(1, h-topBar(c)-96)
	}
	h = max(1, h-npTabsHeight)
	frame := stageFrame{style: style, lines: lines, current: current, pos: pos, w: w, h: h,
		motion: a.stageMotion(c), accent: accent, levels: levels, hasLevels: hasLevels, sparks: a.settings.StageSparks,
		playing: a.pl.Playing(), art: art, trackKey: a.lyricKey(tr), title: tr.Name, artist: tr.ArtistNames(),
		accel: &a.stageAccel}
	if style == "rush" || style == "classic" {
		frame.seekRevision, frame.playbackID = a.pl.StageTempoRevision(), a.pl.StagePlaybackID()
		frame.spectrum = a.settings.StageAnimation.Spectrum
	}
	if style == "52hz" && frame.motion != 0 {
		if energy, ok := a.pl.StageRingEnergy(audioPos); ok {
			frame.ringEnergy = energy
		}
	}
	// 间奏里热评升上来时，律动画面淡出，和歌词页一致（ui_quiet.go）。
	dim, _ := a.quietShown(c, stage, tr, lines, true)
	if style == "ripple" && dim == 0 && a.npT == 1 && a.npShift == 0 {
		// 只裁满宽且位置稳定的区域，边沿留出余量；无歌词、热评和开合动画仍需完整封面。
		r := stage.LayoutBounds()
		if r.X == 0 && r.W == w && r.Y == topBar(c) && r.Y+r.H == windowH-96 && r.H > npTabsHeight+4 {
			a.backdropCache.covered = ui.Rect{X: r.X, Y: r.Y + npTabsHeight + 2, W: r.W, H: r.H - npTabsHeight - 4}
		}
	}
	stage.Children(func() {
		ui.Box(c.Key("safe-area")).Absolute().Top(npTabsHeight).Right(0).Bottom(0).Left(0).Children(func() {
			quietUnder(ui.Box(c.Key("stage-scene")).Absolute().Top(0).Right(0).Bottom(0).Left(0).PassThrough(), dim).Children(func() {
				a.renderStageAnimation(c, frame)
				if a.settings.StageAnimation.Spectrum && frame.hasLevels {
					stageSpectrum(c, w, frame.motion, accent, frame.levels)
				}
			})
			a.stageQuiet(c, dim, min(64, max(36, w*0.045)), w)
		})
	})
	if frame.playing && style != "rush" && style != "classic" && style != "vinyl" {
		switch {
		case frame.motion == 0 || style == "classic" && !a.settings.StageAnimation.Spectrum:
			c.After(stageBoundaryWait(lines, current, pos))
		default:
			// 波形、年轮这类大面积描边一帧要几十毫秒，按 30 帧追只会越拖越久；
			// 它们是背景氛围，20 帧足够顺，能把帧预算让出来。
			c.After(stageInterval(style, a.stageAccel))
		}
	}
}

// stageInterval 是舞台动效请求下一帧的间隔。波光在硬件渲染器上实测单帧不足
// 1ms（离屏 D3D11，1180×780 与 1750×1160 都是），可以按 30 帧请求；软件绘制
// 一帧仍有 25–40ms，继续守 20 帧，免得越追越拖。52Hz 的年轮无论后端都按 20 帧。
func stageInterval(style string, accel bool) time.Duration {
	if style == "ripple" && accel {
		return time.Second / 30
	}
	if stageHeavyStyle(style) {
		return time.Second / 20
	}
	return time.Second / 30
}

// stageHeavyStyle 是每帧要铺满整屏的样式：动感波光的水波、52Hz 的年轮。
func stageHeavyStyle(style string) bool {
	return style == "ripple" || style == "52hz"
}
func (a *app) renderStageAnimation(c *ui.Context, s stageFrame) {
	box := ui.Box(c.Key(s.style)).Absolute().Top(0).Right(0).Bottom(0).Left(0).Clip()
	if s.style == "rush" && !s.preview && s.motion > 0 {
		fade := ui.Animation{Duration: 180 * time.Millisecond}
		box.Transition(ui.ElementTransition{Animation: &fade, Enter: &ui.Motion{}, Exit: &ui.Motion{}})
	}
	box.Children(func() {
		switch s.style {
		case "rush":
			a.renderRushStage(c, s)
		case "classic", "vinyl":
			a.renderStageListMode(c, s)
		case "rainbow", "52hz", "miside", "ripple":
			renderStageColorMode(c, s)
		case "marquee", "galaxy", "jump":
			a.renderStageSceneMode(c, s)
		}
	})
}

func stageSpectrum(c *ui.Context, w, motion float32, accent ui.Color, levels [player.Bands]float32) {
	if motion == 0 {
		return
	}
	ui.Box(c.Key("stage-spectrum")).Absolute().Bottom(8).Left(w * 0.3).Right(w * 0.3).Height(26).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		step := r.W / float32(len(levels))
		for i, level := range levels {
			bar := 2 + level*(r.H-2)*min(1, motion)
			p.Fill(ui.Rect{X: r.X + float32(i)*step, Y: r.Y + r.H - bar, W: step * 0.64, H: bar}, accent.Alpha(0.55), 2)
		}
	})
}
