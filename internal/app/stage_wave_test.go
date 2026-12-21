package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// 纯音乐声波兜底仅在歌词已加载完成、确认为空且未失败、未禁用、非空白样式时启用。
func TestStageWaveFallbackActivatesOnlyWhenConfirmedNoLyrics(t *testing.T) {
	a := newTestApp()
	tr := song("inst", "Ambient Piece")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})

	// 未加载歌词时不启用。
	if a.stageWaveFallbackActive(a.pl.Current()) {
		t.Fatal("wave fallback activated before lyrics loaded")
	}

	// 加载为空歌词时启用。
	a.pl.SetLyrics(nil)
	if !a.stageWaveFallbackActive(a.pl.Current()) {
		t.Fatal("wave fallback did not activate for confirmed empty lyrics")
	}

	// 有歌词时不启用。
	a.pl.SetLyrics([]lyrics.Line{{At: 0, Text: "Hello"}})
	if a.stageWaveFallbackActive(a.pl.Current()) {
		t.Fatal("wave fallback activated for track with lyrics")
	}

	// 关闭开关或选空白样式时不启用。
	a.pl.SetLyrics(nil)
	a.settings.StageDisableNoLyricsWave = true
	if a.stageWaveFallbackActive(a.pl.Current()) {
		t.Fatal("wave fallback activated when disabled")
	}
	a.settings.StageDisableNoLyricsWave = false
	a.settings.StageStyle = "mod:blank:blank"
	if a.stageWaveFallbackActive(a.pl.Current()) {
		t.Fatal("wave fallback activated on blank style")
	}
}

// 三种声波样式在无歌词时直接挂载、不显示网页加载遮罩，且暂停衰减后不再请求空闲帧。
func TestStageWaveRendersAllThreeStylesAndSettlesToZeroIdleFrames(t *testing.T) {
	a := newTestApp()
	tr := song("inst", "Night Rain", "Composer")
	tr.Source = "fake"
	tr.Duration = 120_000
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	a.stageWeb.open, a.stageWeb.opening = true, true
	a.nowPlaying.Set(true)
	a.npPane.Set(paneStage)

	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if _, ok := tt.Find(T("Preparing lyric stage…")); ok {
		t.Fatal("loading overlay covered the native wave stage")
	}
	for _, styleID := range []string{"aurora", "halo", "prism"} {
		a.settings.StageWaveStyle = styleID
		bump(a.settingsRev)
		settled(tt)
		if tt.FrameRequested() {
			t.Fatalf("paused wave style %q kept requesting idle frames", styleID)
		}
	}
}

// 频谱插值在边界与中点连续有效，且声波平滑状态在静音输入后能自然衰减归零。
func TestStageWaveSpectrumInterpolationAndSmoothing(t *testing.T) {
	var bands [player.Bands]float32
	bands[0] = 1
	bands[player.Bands-1] = 0.5
	if got := sampleSpectrum(bands, 0); got != 1 {
		t.Fatalf("sampleSpectrum(0) = %v, want 1", got)
	}
	if got := sampleSpectrum(bands, 1); got != 0.5 {
		t.Fatalf("sampleSpectrum(1) = %v, want 0.5", got)
	}
	mid := sampleSpectrum(bands, 0.02)
	if mid <= 0 || mid >= 1 {
		t.Fatalf("sampleSpectrum(0.02) = %v, want value between 0 and 1", mid)
	}

	var st stageWaveState
	now := time.Unix(1000, 0)
	st.step(now, bands, true, true, 1)
	if !st.active() {
		t.Fatal("wave state did not activate on loud input")
	}
	var silence [player.Bands]float32
	for range 200 {
		now = now.Add(33 * time.Millisecond)
		st.step(now, silence, false, false, 1)
	}
	if st.active() {
		t.Fatal("wave state did not settle to inactive after silence")
	}
}
