package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 用实际窗口和完整播放页测量；歌词已经出场、正在换句、历史年轮叠满的负载不同。
func BenchmarkStageFullscreen(b *testing.B) {
	for _, style := range []string{"ripple", "52hz"} {
		for _, phase := range []struct {
			name string
			at   time.Duration
		}{{"steady", time.Second}, {"entrance", stagePreviewLyricsZH[1].At}, {"history", 8 * time.Second}} {
			b.Run(style+"/"+phase.name, func(b *testing.B) {
				a := newTestApp()
				tr := song("bench-fullscreen", "律动演示", "示例歌手")
				tr.Duration, tr.Album.ImageURL = 20000, "bench-cover"
				a.pl.Cue([]music.Track{tr})
				giveCover(a, tr.Album.ImageURL, coverImage(ui.RGB(96, 62, 118), ui.RGB(52, 118, 128)))
				a.pl.SetLyrics(stagePreviewLyricsZH)
				a.settings.StageStyle = style
				a.nowPlaying, a.npPane = true, paneStage
				pos := phase.at - 500*time.Millisecond
				tt := ui.NewTester(func(c *ui.Context) { a.pl.Hold(pos); a.view(c) }, 1750, 1160)
				tt.SetDark(true)
				settled(tt)
				for pos < phase.at-50*time.Millisecond {
					pos += 50 * time.Millisecond
					tt.Frame()
				}
				// 固定在这 600ms 内，增加 benchtime 不会把换句基准变成歌尾空场。
				b.ResetTimer()
				for i := range b.N {
					pos = phase.at + time.Duration(i%12)*50*time.Millisecond
					tt.Frame()
				}
			})
		}
	}
}
