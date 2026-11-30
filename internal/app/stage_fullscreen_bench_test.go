package app

import (
	"fmt"
	"slices"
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

// 每轮依次播过三句，不回绕复用同一句的热缓存；Frame 包含完整软件播放页，不含等待呈现的时间。
func BenchmarkStagePlayback(b *testing.B) {
	for _, style := range []string{"marquee", "ripple"} {
		for _, size := range [][2]int{{1180, 780}, {1750, 1160}} {
			b.Run(fmt.Sprintf("%s/%dx%d", style, size[0], size[1]), func(b *testing.B) {
				var samples, cold, warm []time.Duration
				var change [2]time.Duration
				var lineCosts [3][]time.Duration
				for range b.N {
					a := newTestApp()
					tr := song("bench-fullscreen", "律动演示", "示例歌手")
					tr.Duration, tr.Album.ImageURL = 20000, "bench-cover"
					a.pl.Cue([]music.Track{tr})
					giveCover(a, tr.Album.ImageURL, coverImage(ui.RGB(96, 62, 118), ui.RGB(52, 118, 128)))
					a.pl.SetLyrics(stagePreviewLyricsZH)
					a.nowPlaying, a.npPane, a.settings.StageStyle = true, paneQueue, style
					pos := 900 * time.Millisecond
					tt := ui.NewTesterWith(func(c *ui.Context) { a.pl.Hold(pos); a.view(c) }, size[0], size[1], ui.TesterOptions{Dark: true})
					settled(tt)
					a.npPane = paneStage
					for i := range 161 {
						pos = (900 + time.Duration(i)*50) * time.Millisecond
						start := time.Now()
						tt.Frame()
						cost := time.Since(start)
						switch {
						case i == 0:
							cold = append(cold, cost)
						case i < 6:
							warm = append(warm, cost)
						default:
							samples = append(samples, cost)
						}
						line := 0
						for j, l := range stagePreviewLyricsZH[1:] {
							dt := pos - l.At
							if dt >= 0 {
								line = j + 1
							}
							if dt >= -300*time.Millisecond && dt <= 550*time.Millisecond {
								change[j] = max(change[j], cost)
							}
						}
						if i >= 6 {
							lineCosts[line] = append(lineCosts[line], cost)
						}
					}
				}
				slices.Sort(samples)
				for _, p := range []int{50, 95, 99} {
					b.ReportMetric(float64(samples[(len(samples)*p+99)/100-1])/1e6, fmt.Sprintf("ms/p%d", p))
				}
				b.ReportMetric(float64(slices.Max(cold))/1e6, "ms/first")
				b.ReportMetric(float64(slices.Max(warm))/1e6, "ms/warmMax")
				b.ReportMetric(float64(max(change[0], change[1]))/1e6, "ms/changeMax")
				for j, peak := range change {
					b.ReportMetric(float64(peak)/1e6, fmt.Sprintf("ms/change%d", j+1))
				}
				for j, group := range lineCosts {
					slices.Sort(group)
					b.ReportMetric(float64(group[(len(group)-1)/2])/1e6, fmt.Sprintf("ms/line%dp50", j+1))
				}
			})
		}
	}
}
