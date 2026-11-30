//go:build windows

package app

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/recognition"
)

// threeSeconds is a clip the fingerprint takes: 3 seconds at 48 kHz.
func threeSeconds() []float32 {
	return make([]float32, 48000*recognition.Seconds)
}

// untilPhase runs what the app posts until the panel reaches phase, and gives
// up rather than letting a stuck round hang the test run.
func untilPhase(t *testing.T, ch chan func(), a *app, phase recPhase) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		if a.recognition.phase == phase {
			return
		}
		select {
		case fn := <-ch:
			fn()
		case <-deadline:
			t.Fatalf("panel never reached phase %d, at %d", phase, a.recognition.phase)
		}
	}
}

// Clicking the entry starts a round: the panel opens, and the recorder is
// made off the main thread.
func TestRecognitionEntryStartsRound(t *testing.T) {
	a := newTestApp()
	started := make(chan struct{}, 1)
	a.recognitionCapture = func() (audioCapture, error) {
		capture := newFakeCapture()
		started <- struct{}{}
		return capture, nil
	}
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if err := tt.Click("Listen for a song"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the recorder was never made")
	}
	if !a.recognition.open || a.recognition.phase != recListening {
		t.Fatalf("panel = %+v", a.recognition)
	}
	a.stopRecognition()
}

// A round while the app plays listens to the app's own sound: playback is
// left running, and the panel knows it is not the room.
func TestRecognitionListensToPlayingAudio(t *testing.T) {
	a := newTestApp()
	a.pl.Hold(0)
	started := make(chan struct{}, 1)
	a.recognitionCapture = func() (audioCapture, error) {
		started <- struct{}{}
		return newFakeCapture(), nil
	}
	a.startRecognition()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the recorder was never made")
	}
	if !a.recognition.internal {
		t.Fatal("the round listens to the microphone while the app plays")
	}
	if !a.pl.Playing() {
		t.Fatal("starting a round paused playback")
	}
	a.stopRecognition()
}

// A round already open is not replaced by a second one.
func TestRecognitionStartsOneRound(t *testing.T) {
	a := newTestApp()
	var created atomic.Int32
	a.recognitionCapture = func() (audioCapture, error) {
		created.Add(1)
		return newFakeCapture(), nil
	}
	a.startRecognition()
	a.startRecognition()
	if got := created.Load(); got > 1 {
		t.Fatalf("created %d recorders, want one", got)
	}
	a.stopRecognition()
}

// Cancelling the round releases the recorder, and what the recorder answers
// after that changes nothing.
func TestRecognitionCancelReleasesCapture(t *testing.T) {
	a := newTestApp()
	capture := newFakeCapture()
	a.recognitionCapture = func() (audioCapture, error) { return capture, nil }
	a.startRecognition()
	select {
	case <-capture.started:
	case <-time.After(2 * time.Second):
		t.Fatal("the recorder never started")
	}
	a.stopRecognition()
	deadline := time.After(2 * time.Second)
	for capture.closed.Load() == 0 {
		select {
		case <-deadline:
			t.Fatal("the recorder was not released")
		case <-time.After(5 * time.Millisecond):
		}
	}
	if a.recognition.open || a.recognition.phase != recIdle {
		t.Fatalf("the panel outlived the round: %+v", a.recognition)
	}
	// 迟到的一轮不能再打开面板或改状态。
	a.finishRecognition(a.recognition.gen+1, []recognition.Candidate{{Name: "Late"}}, nil)
	if a.recognition.open || len(a.recognition.candidates) != 0 {
		t.Fatalf("a late round changed the panel: %+v", a.recognition)
	}
}

// A round that answers shows its candidates; the panel offers a search, and
// the fingerprint is all the service was asked about.
func TestRecognitionShowsCandidates(t *testing.T) {
	a := newTestApp()
	posts := posts(a)
	capture := newFakeCapture()
	capture.pcm, capture.rate = threeSeconds(), 48000
	a.recognitionCapture = func() (audioCapture, error) { return capture, nil }
	matcher := newFakeMatcher()
	matcher.candidates = []recognition.Candidate{{Service: recognition.Service, ID: "1", Name: "Song", Artists: []string{"Artist"}}}
	a.recognitionClient = matcher
	a.startRecognition()
	close(capture.release)
	untilPhase(t, posts, a, recDone)
	if len(a.recognition.candidates) != 1 || a.recognition.candidates[0].Name != "Song" {
		t.Fatalf("candidates = %+v", a.recognition.candidates)
	}
	select {
	case <-matcher.asked:
	default:
		t.Fatal("the service was never asked")
	}
	matcher.mu.Lock()
	rawdata, duration := matcher.rawdata, matcher.duration
	matcher.mu.Unlock()
	if rawdata == "" || duration != recognition.Seconds {
		t.Fatalf("asked with %d bytes and duration %d", len(rawdata), duration)
	}
	a.stopRecognition()
}

// A round that could not ask says so; trying again begins a new one.
func TestRecognitionFailureRetries(t *testing.T) {
	a := newTestApp()
	posts := posts(a)
	capture := newFakeCapture()
	capture.pcm, capture.rate = threeSeconds(), 48000
	a.recognitionCapture = func() (audioCapture, error) { return capture, nil }
	matcher := newFakeMatcher()
	matcher.err = errors.New("service down")
	a.recognitionClient = matcher
	a.startRecognition()
	close(capture.release)
	untilPhase(t, posts, a, recFailed)
	if a.recognition.failure != recService {
		t.Fatalf("failure = %d", a.recognition.failure)
	}
	// 重试换一个新采集器，旧的一轮不再改写面板。
	a.recognitionCapture = func() (audioCapture, error) { return newFakeCapture(), nil }
	a.restartRecognition()
	if !a.recognition.open || a.recognition.phase != recListening {
		t.Fatalf("retry did not begin a round: %+v", a.recognition)
	}
	a.stopRecognition()
}

// A no-match answer is a finished round with nothing found, not a failure.
func TestRecognitionNoMatch(t *testing.T) {
	a := newTestApp()
	posts := posts(a)
	capture := newFakeCapture()
	capture.pcm, capture.rate = threeSeconds(), 48000
	a.recognitionCapture = func() (audioCapture, error) { return capture, nil }
	matcher := newFakeMatcher()
	matcher.err = recognition.ErrNoMatch
	a.recognitionClient = matcher
	a.startRecognition()
	close(capture.release)
	untilPhase(t, posts, a, recDone)
	if !a.recognition.noMatch || a.recognition.failure != recOK {
		t.Fatalf("state = %+v", a.recognition)
	}
	a.stopRecognition()
}
