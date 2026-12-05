package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// probeLyrics builds song-length lyrics because three preview lines understate cache rebuild work.
func probeLyrics(prefix string, n int) *music.Lyrics {
	l := &music.Lyrics{}
	for i := range n {
		l.Lines = append(l.Lines, music.LyricLine{
			Start: int64(i) * 3000,
			End:   int64(i)*3000 + 2600,
			Text:  fmt.Sprintf("%s line %d: let the evening wind pass slowly", prefix, i+1),
		})
	}
	return l
}

// BenchmarkStageSwitch measures the actual Next call and the following main-thread frames.
func BenchmarkStageSwitch(b *testing.B) {
	for _, style := range []string{"marquee", "ripple", "52hz"} {
		b.Run(style, func(b *testing.B) {
			var steady, nextCall, switched, lyricFrame []time.Duration
			for range b.N {
				b.StopTimer()
				a := newTestApp()
				tracks := []music.Track{
					song("bench-a", "Northern Lights", "Example Artist"),
					song("bench-b", "Evening Wind", "Example Artist"),
				}
				for i := range tracks {
					tracks[i].Source = "fake"
					tracks[i].Duration = 240000
				}
				a.pl.Cue(tracks)
				a.pl.SetLyrics(lyrics.FromSource(probeLyrics("Northern Lights", 80)))
				a.settings.StageStyle = style
				a.nowPlaying, a.npPane = true, paneStage
				pos := time.Minute
				tt := ui.NewTesterWith(func(c *ui.Context) { a.pl.Hold(pos); a.view(c) }, 1750, 1160, ui.TesterOptions{Dark: true})
				settled(tt)
				b.StartTimer()
				for range 8 {
					start := time.Now()
					tt.Frame()
					steady = append(steady, time.Since(start))
				}
				start := time.Now()
				a.pl.Next()
				nextCall = append(nextCall, time.Since(start))
				start = time.Now()
				tt.Frame()
				switched = append(switched, time.Since(start))
				a.pl.SetLyrics(lyrics.FromSource(probeLyrics("Evening Wind", 80)))
				start = time.Now()
				tt.Frame()
				lyricFrame = append(lyricFrame, time.Since(start))
			}
			slices.Sort(steady)
			slices.Sort(nextCall)
			slices.Sort(switched)
			slices.Sort(lyricFrame)
			b.ReportMetric(float64(steady[len(steady)*95/100])/1e6, "ms/steadyP95")
			b.ReportMetric(float64(nextCall[len(nextCall)*95/100])/1e6, "ms/nextP95")
			b.ReportMetric(float64(switched[len(switched)*95/100])/1e6, "ms/firstFrameP95")
			b.ReportMetric(float64(lyricFrame[len(lyricFrame)*95/100])/1e6, "ms/lyricFrameP95")
		})
	}
}
