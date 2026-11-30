package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 波光切到无歌词时，舞台中间必须重新露出封面，不能沿用上一帧的遮挡范围。
func TestRippleBackdropRevealedWithoutLyrics(t *testing.T) {
	a := newTestApp()
	tr := song("stage-backdrop", "歌曲", "歌手")
	tr.Album.ImageURL = "backdrop-cover"
	a.pl.Cue([]music.Track{tr})
	giveCover(a, tr.Album.ImageURL, coverImage(ui.RGB(165, 122, 130), ui.RGB(99, 178, 163)))
	a.pl.SetLyrics(stagePreviewLyricsZH)
	a.pl.Hold(time.Second)
	a.nowPlaying, a.npPane, a.settings.StageStyle = true, paneStage, "ripple"
	tt := ui.NewTester(a.view, 800, 600)
	settled(tt)
	tt.Frame()
	if a.backdropCache.covered.H == 0 {
		t.Fatal("稳定的波光舞台没有遮挡封面")
	}
	a.pl.SetLyrics(nil)
	tt.Frame()
	if a.backdropCache.covered.H != 0 {
		t.Fatal("无歌词时仍然裁掉了封面中部")
	}
}
