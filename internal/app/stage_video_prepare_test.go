package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// 过去节拍收到的音频位置始终为零，且准备耗时会让短片的歌词直接跳到末尾。
func TestStageVideoClockFollowsOutputFrames(t *testing.T) {
	job := &stageVideoJob{epoch: 7, levels: make([][player.Bands]float32, 46)}
	job.levels[45][0] = 0.75
	first := job.frameClock(0)
	if first.Pos != 0 || first.Media != 0 || first.Rate != 0 {
		t.Fatal("the renderer clock can advance during preparation")
	}
	mid := job.frameClock(45)
	if !mid.Playing || mid.Epoch != job.epoch || mid.Media != 1.5 || mid.Pos != mid.Media || len(mid.Levels) == 0 || mid.Levels[0] != 0.75 {
		t.Fatalf("lyrics, beat position and spectrum disagree: %+v", mid)
	}
	if next := job.frameClock(60); next.Media != 2 || next.Pos != 2 || len(next.Levels) != 0 {
		t.Fatalf("short spectrum stalled the clock or repeated a beat: %+v", next)
	}
}

// 没有频谱时不会发起分析，正常发起时要等到舞台明确通知就绪，不能光凭磁盘有缓存就录制。
func TestStageVideoAnalysisWaitsOnlyWhenRequested(t *testing.T) {
	a := newTestApp()
	a.stageWeb.beats.dir = t.TempDir()
	job := &stageVideoJob{track: song("1", "demo"), options: stageVideoOptions{beats: true}, out: make(chan stageWebUpdate, 2)}
	job.setAudioPath("tone.wav")
	a.stageVideo = job
	defer a.stopStageVideo(job)
	a.pushStageVideoScene(job)
	if !job.analysisReady || job.analysisTimer != nil {
		t.Fatal("waiting for an analysis that was never requested")
	}
	key := a.stageSong(&job.track).key
	if err := os.WriteFile(filepath.Join(a.stageWeb.beats.dir, key+".json"), []byte(`{"beats":[0.5]}`), 0600); err != nil {
		t.Fatal(err)
	}
	job.analysisReady = false
	job.levels = make([][player.Bands]float32, 1)
	a.pushStageVideoScene(job)
	if job.analysisReady || job.analysisTimer == nil {
		t.Fatal("started before the stage applied its cached beats")
	}
	a.stageVideoAction(job, "analysis-ready", job.epoch, nil)
	if !job.analysisReady || job.analysisTimer != nil {
		t.Fatal("renderer confirmation left the analysis timer running")
	}
}

// 准备阶段要把音源的文件下载到临时目录，再算出整首的离线频谱；这是导出
// 画面有律动、且不占用播放器的前提。
func TestPrepareStageVideoAnalyzesAudio(t *testing.T) {
	const rate = 44100
	const seconds = 3
	samples := make([]int16, rate*seconds*2)
	for i := 0; i < rate*seconds; i++ {
		v := int16(math.Sin(2*math.Pi*440*float64(i)/rate) * 0.4 * 32767)
		samples[i*2], samples[i*2+1] = v, v
	}
	audio := filepath.Join(t.TempDir(), "tone.wav")
	if err := os.WriteFile(audio, testWAV(rate, samples), 0o644); err != nil {
		t.Fatal(err)
	}

	a := newTestApp()
	a.pl.Cache = player.NewCache(t.TempDir(), 64<<20)
	a.postFn = func(fn func()) { fn() }
	src := fake(a)
	src.stream = func(id, quality string) (*music.Stream, error) {
		return &music.Stream{URL: "file:///" + filepath.ToSlash(audio), Type: "wav"}, nil
	}
	src.lyrics = func(id string) (*music.Lyrics, error) {
		return &music.Lyrics{LRC: "[00:01]第一句\n[00:02]第二句"}, nil
	}

	tr := music.Track{Source: "fake", ID: "stage-video-audio", Name: "频谱测试", Duration: seconds * 1000}
	job := &stageVideoJob{track: tr, src: src, quality: "high", duration: seconds * time.Second}
	job.ctx, job.cancel = context.WithCancel(context.Background())
	defer job.cancel()
	a.stageVideo = job
	defer func() { a.stageVideo = nil }()

	a.prepareStageVideo(job, true)
	if !job.prepared {
		t.Fatal("preparation did not finish")
	}
	if job.audioPath == "" {
		t.Fatal("no audio was downloaded")
	}
	if len(job.levels) != seconds*30 {
		t.Fatalf("got %d level frames, want %d", len(job.levels), seconds*30)
	}
	var peak float32
	for _, bands := range job.levels {
		for _, v := range bands {
			if v > peak {
				peak = v
			}
		}
	}
	if peak < 0.1 {
		t.Fatalf("the tone has no energy: peak %f", peak)
	}
	if !job.linesLoaded || len(job.lines) == 0 {
		t.Fatal("lyrics were not loaded for a track that is not playing")
	}
}

func testWAV(rate int, samples []int16) []byte {
	data := make([]byte, len(samples)*2)
	for i, v := range samples {
		binary.LittleEndian.PutUint16(data[i*2:], uint16(v))
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint16(2))
	binary.Write(&b, binary.LittleEndian, uint32(rate))
	binary.Write(&b, binary.LittleEndian, uint32(rate*2*2))
	binary.Write(&b, binary.LittleEndian, uint16(4))
	binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}
