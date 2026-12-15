package app

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/recognition"
)

// fakeCapture is a recorder that answers with what the test set, after the
// test lets it, and counts how often it was closed.
type fakeCapture struct {
	pcm     []float32
	rate    int
	err     error
	release chan struct{}
	once    sync.Once
	started chan struct{}
	closed  atomic.Int32
}

func newFakeCapture() *fakeCapture {
	return &fakeCapture{release: make(chan struct{}), started: make(chan struct{})}
}

func (c *fakeCapture) Capture(ctx context.Context, seconds int, progress func(float32)) ([]float32, int, error) {
	c.once.Do(func() { close(c.started) })
	progress(0.5)
	select {
	case <-c.release:
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	}
	if c.err != nil {
		return nil, 0, c.err
	}
	return c.pcm, c.rate, nil
}

func (c *fakeCapture) Close() { c.closed.Add(1) }

// fakeMatcher is the service, answering with what the test set and noting
// the fingerprint it was asked about.
type fakeMatcher struct {
	mu         sync.Mutex
	candidates []recognition.Candidate
	err        error
	rawdata    string
	duration   int
	asked      chan struct{}
}

func newFakeMatcher() *fakeMatcher { return &fakeMatcher{asked: make(chan struct{})} }

func (m *fakeMatcher) Recognize(ctx context.Context, rawdata string, duration, limit int) ([]recognition.Candidate, error) {
	m.mu.Lock()
	m.rawdata, m.duration = rawdata, duration
	candidates, err := m.candidates, m.err
	m.mu.Unlock()
	select {
	case <-m.asked:
	default:
		close(m.asked)
	}
	return candidates, err
}

// fakeAudio is the player's sound as OpenAudio gives it: interleaved frames
// from where it was positioned, and nothing past its end.
type fakeAudio struct {
	rate, channels int
	frames         []float32 // interleaved, left then right
	pos            int       // the frame Read returns next
	from           int64
	closed         atomic.Int32
}

func (f *fakeAudio) SampleRate() int { return f.rate }
func (f *fakeAudio) Channels() int   { return f.channels }

func (f *fakeAudio) SetPosition(frame int64) error {
	f.from, f.pos = frame, int(frame)
	return nil
}

func (f *fakeAudio) Read(dst []float32) (int, error) {
	n := 0
	for (f.pos+1)*f.channels <= len(f.frames) && n+f.channels <= len(dst) {
		copy(dst[n:n+f.channels], f.frames[f.pos*f.channels:(f.pos+1)*f.channels])
		f.pos++
		n += f.channels
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func (f *fakeAudio) Close() error {
	f.closed.Add(1)
	return nil
}

// The app's own audio is read from where playback was, mixed down to mono,
// and the shared stream is let go when the round ends.
func TestPlayerCaptureReadsPlayingAudio(t *testing.T) {
	rate, seconds := 8000, 3
	// 左声道 0.5、右声道 0.25，混音后应是 0.375。2 秒处起还有整段 3 秒。
	frames := make([]float32, (seconds*rate+2*rate)*2)
	for i := 0; i < len(frames); i += 2 {
		frames[i], frames[i+1] = 0.5, 0.25
	}
	src := &fakeAudio{rate: rate, channels: 2, frames: frames}
	c := &playerCapture{src: src, from: 2 * time.Second}
	var last float32
	pcm, gotRate, err := c.Capture(context.Background(), seconds, func(done float32) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	if gotRate != rate || len(pcm) != seconds*rate {
		t.Fatalf("got %d samples at %d Hz", len(pcm), gotRate)
	}
	if src.from != int64(2*rate) {
		t.Fatalf("read from frame %d, want %d", src.from, 2*rate)
	}
	if pcm[0] != 0.375 || pcm[len(pcm)-1] != 0.375 {
		t.Fatalf("mix = %v … %v", pcm[0], pcm[len(pcm)-1])
	}
	if last != 1 {
		t.Fatalf("progress ended at %v", last)
	}
	c.Close()
	c.Close()
	if src.closed.Load() != 1 {
		t.Fatalf("closed %d times", src.closed.Load())
	}
}

// A song that ends before the clip is complete cannot make a fingerprint:
// it fails as bad audio rather than a service problem.
func TestPlayerCaptureShortSong(t *testing.T) {
	src := &fakeAudio{rate: 8000, channels: 2, frames: make([]float32, 8000*2)}
	c := &playerCapture{src: src}
	if _, _, err := c.Capture(context.Background(), 3, nil); !errors.Is(err, recognition.ErrBadAudio) {
		t.Fatalf("err = %v", err)
	}
}

// Cancelling the round stops reading instead of waiting for the clip.
func TestPlayerCaptureCancelled(t *testing.T) {
	src := &fakeAudio{rate: 8000, channels: 2, frames: make([]float32, 8000*3*2)}
	c := &playerCapture{src: src}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := c.Capture(ctx, 3, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

// Pressing a candidate searches the app's sources for the song it names: no
// ID is turned into a source's, nothing is queued, liked or played. This is
// the panel's own behaviour on every platform: only the entry is Windows'.
func TestRecognitionCandidateSearches(t *testing.T) {
	a := newTestApp()
	var likes atomic.Int32
	fake(a).search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
		return &music.SearchResult{}, nil
	}
	fake(a).like = func(string, bool) error {
		likes.Add(1)
		return nil
	}
	// 候选结果只在面板里显示；用户按下它才发起搜索。
	a.recognition = recognitionState{
		open:  ui.NewSignal(true),
		phase: recDone,
		candidates: []recognition.Candidate{
			{Service: recognition.Service, ID: "123", Name: "Song Name", Artists: []string{"Artist A", "Artist B"}},
		},
	}
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click("Song Name"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.route.page != pageSearch || a.route.query != "Song Name Artist A Artist B" {
		t.Fatalf("route = %+v", a.route)
	}
	if a.route.kind != music.SearchTracks {
		t.Fatalf("kind = %v", a.route.kind)
	}
	if a.pl.Current() != nil {
		t.Fatal("a candidate started playing")
	}
	// 识曲候选不会自己收藏：收藏只会在用户对真实来源曲目操作时发生。
	if likes.Load() != 0 {
		t.Fatalf("a candidate liked %d songs", likes.Load())
	}
	if ensureSignal(&a.recognition.open).Get() || a.recognition.phase != recIdle {
		t.Fatalf("the panel outlived the search: %+v", a.recognition)
	}
	// 搜索历史按现有搜索规则记录，但识曲面板本身不写别的状态。
	found := false
	for _, h := range a.settings.SearchHistory {
		found = found || h == "Song Name Artist A Artist B"
	}
	if !found {
		t.Fatalf("search history = %v", a.settings.SearchHistory)
	}
}

// The listener starting playback during a round stops it: their action wins
// over the round, which was told to pause.
func TestRecognitionPlaybackCancelsListening(t *testing.T) {
	a := newTestApp()
	a.recognition = recognitionState{open: ui.NewSignal(true), phase: recListening, gen: 1}
	a.pl.Hold(0)
	a.recognitionPlaybackChanged()
	if ensureSignal(&a.recognition.open).Get() || a.recognition.phase != recIdle {
		t.Fatalf("the round kept listening: %+v", a.recognition)
	}
}

// 系统输出没有任何包时按“没听到”提示，而不是识曲服务失败。
func TestRecognitionSilentErrorMapsToSilence(t *testing.T) {
	if got := recognitionFailureOf(errRecognitionSilent); got != recSilence {
		t.Fatalf("failure = %d, want recSilence", got)
	}
}
