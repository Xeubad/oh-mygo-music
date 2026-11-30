package app

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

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
		open:  true,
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
	if a.recognition.open || a.recognition.phase != recIdle {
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
	a.recognition = recognitionState{open: true, phase: recListening, gen: 1}
	a.pl.Hold(0)
	a.recognitionPlaybackChanged()
	if a.recognition.open || a.recognition.phase != recIdle {
		t.Fatalf("the round kept listening: %+v", a.recognition)
	}
}
