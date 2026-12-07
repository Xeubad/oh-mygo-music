package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mygo-music/internal/music"
)

// 缓存模式只能拿已知录音的事件；切换录音后，旧页面不能继续读取上一文件。
func TestStageAnalysisIsolation(t *testing.T) {
	a := newTestApp()
	s := &a.stageWeb
	s.token = "fixture"
	s.beats.dir = t.TempDir()
	key := strings.Repeat("a", 64)
	events := []byte(`{"beats":[1,2],"downbeats":[1]}`)
	if err := os.WriteFile(filepath.Join(s.beats.dir, key+".json"), events, 0600); err != nil {
		t.Fatal(err)
	}
	read := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.serveStageAnalysis(w, httptest.NewRequest(http.MethodGet, "http://mygostage.localhost"+path, nil))
		return w
	}
	if w := read("/analysis/fixture/events?key=" + key); w.Code != 200 || w.Body.String() != string(events) {
		t.Fatalf("cached beats: %v", w.Code)
	}
	if w := read("/analysis/invalid/events?key=" + key); w.Code != 404 {
		t.Fatal("invalid session read beats")
	}
	if w := read("/analysis/fixture/events?key=../file"); w.Code != 404 {
		t.Fatal("accepted a path as a recording key")
	}
	if err := installStageModels(context.Background(), s.beats.dir, false); !os.IsNotExist(err) {
		t.Fatalf("cache-only model check: %v", err)
	}
	a.settings.StageBeatMode = "cached"
	a.setStageAnalysisTrack(&music.Track{ID: "a"}, 1)
	if s.beats.audio.Load() != nil {
		t.Fatal("cached mode exposed audio")
	}
	audio := filepath.Join(t.TempDir(), "fixture.wav")
	if err := os.WriteFile(audio, []byte("original recording"), 0600); err != nil {
		t.Fatal(err)
	}
	s.beats.ready.Store(true)
	s.beats.audio.Store(&stageAudioFile{path: audio, address: "/analysis/fixture/1/audio"})
	if w := read("/analysis/fixture/1/audio"); w.Code != 200 || w.Body.String() != "original recording" {
		t.Fatal("authorized recording unavailable")
	}
	s.beats.audio.Store(nil)
	if w := read("/analysis/fixture/1/audio"); w.Code != 404 {
		t.Fatal("old recording remained readable")
	}
}
