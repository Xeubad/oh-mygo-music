package player

import (
	"testing"
	"testing/synctest"
	"time"

	"mygo-music/internal/music"
)

type recordingSource struct{ *transitionSource }

func (source recordingSource) Stream(id, quality string) (*music.Stream, error) {
	stream, err := source.transitionSource.Stream(id, quality)
	if stream != nil {
		stream.PlaybackID = "recording:" + id
	}
	return stream, err
}

// 普通开播也应保存录音身份，否则重启和定位后无法恢复版本专属的歌词校准。
func TestLoadedRecordingIdentitySurvivesRestoreAndSeek(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		current, posted, source := transitionPlayerFixture(t)
		current.Transitions = nil
		current.Source = func(string) music.Source { return recordingSource{source} }
		current.PlayQueue([]music.Track{{ID: "a", Source: "test", Duration: 4000}}, 0)
		for range 12 {
			synctest.Wait()
			pumpTransitionPosts(posted)
		}
		session, ok := current.Session()
		if !ok || current.Current().PlaybackID != "recording:a" || session.Queue[0].PlaybackID != "recording:a" {
			t.Fatalf("recording identity not retained: %+v", session)
		}
		current.Seek(time.Second)
		if current.Current().PlaybackID != "recording:a" {
			t.Fatal("seek lost recording")
		}
		session.Position = 1000
		current.Restore(session)
		for range 12 {
			synctest.Wait()
			pumpTransitionPosts(posted)
		}
		if current.Current().PlaybackID != "recording:a" || current.Position() != time.Second || current.Playing() {
			t.Fatalf("restored recording/position mismatch: %+v %v", current.Current(), current.Position())
		}
		current.stop()
		time.Sleep(200 * time.Millisecond)
		pumpTransitionPosts(posted)
	})
}
