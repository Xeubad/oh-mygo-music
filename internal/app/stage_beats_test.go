package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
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

// 导出页拿到的带轮次地址曾返回空的 200，导致节拍分析静默跳过。任务结束后同一地址必须失效。
func TestStageVideoAnalysisAudio(t *testing.T) {
	a := newTestApp()
	path := filepath.Join(t.TempDir(), "demo.wav")
	if err := os.WriteFile(path, []byte("demo audio"), 0600); err != nil {
		t.Fatal(err)
	}
	a.stageWeb.beats.ready.Store(true)
	a.stageWeb.token = "playback"
	playing := newStageAudioFile(a.stageWeb.token, 1)
	playing.path = filepath.Join(t.TempDir(), "playing.wav")
	if err := os.WriteFile(playing.path, []byte("playing audio"), 0600); err != nil {
		t.Fatal(err)
	}
	a.stageWeb.beats.audio.Store(playing)
	job := &stageVideoJob{
		token: "export", epoch: 7, track: song("1", "demo"), options: stageVideoOptions{beats: true},
		audioPath: path, levels: make([][player.Bands]float32, 1), out: make(chan stageWebUpdate, 1),
	}
	a.stageVideo = job
	defer a.stopStageVideo(job)
	a.pushStageVideoScene(job)
	address := job.scene["audio"].(string)
	read := func(address string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "http://mygostage.localhost"+address, nil)
		a.serveStageAnalysis(w, r)
		return w
	}
	if w := read(address); w.Code != http.StatusOK || w.Body.String() != "demo audio" {
		t.Fatalf("export audio %s returned %d (%d bytes)", address, w.Code, w.Body.Len())
	}
	if w := read(playing.address); w.Body.String() != "playing audio" {
		t.Fatal("export replaced the playing track")
	}
	if w := read("/analysis/export/6/audio"); w.Code != http.StatusNotFound {
		t.Fatal("stale recording address accepted")
	}
	a.stopStageVideo(job)
	if w := read(address); w.Code != http.StatusNotFound {
		t.Fatal("audio remained available after the export ended")
	}
	if w := read(playing.address); w.Body.String() != "playing audio" {
		t.Fatal("stopping the export revoked the playing track")
	}
}

// 缓存元数据没有录音身份时无法比较，放行；两边都有身份且不同才拒绝。
func TestStageAudioRecordingMismatch(t *testing.T) {
	dir := t.TempDir()
	c := player.NewCache(dir, 1<<30)
	body := []byte("original recording")
	sum := sha256.Sum256([]byte("src\x00song"))
	key := hex.EncodeToString(sum[:16]) + "-lossless"
	write := func(stream music.Stream) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, key+".flac"), body, 0600); err != nil {
			t.Fatal(err)
		}
		meta, _ := json.Marshal(stream)
		if err := os.WriteFile(filepath.Join(dir, key+".json"), meta, 0600); err != nil {
			t.Fatal(err)
		}
	}
	track := music.Track{Source: "src", ID: "song"}
	write(music.Stream{Type: "flac", Quality: "lossless", Size: int64(len(body))})
	if f := c.OpenStageAudio(track, "live"); f == nil {
		t.Fatal("cache without recording identity refused open")
	} else {
		f.Close()
	}
	write(music.Stream{Type: "flac", Quality: "lossless", Size: int64(len(body)), PlaybackID: "studio"})
	if f := c.OpenStageAudio(track, "studio"); f == nil {
		t.Fatal("matching recording refused open")
	} else {
		f.Close()
	}
	if f := c.OpenStageAudio(track, "live"); f != nil {
		f.Close()
		t.Fatal("mismatched recording opened the cached file")
	}
}
