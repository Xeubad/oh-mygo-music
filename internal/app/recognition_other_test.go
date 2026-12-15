//go:build !windows

package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Off Windows the app has no recognition entry, and asking for a round does
// nothing at all: no panel, and no recorder made.
func TestRecognitionEntryHiddenOffWindows(t *testing.T) {
	a := newTestApp()
	made := 0
	a.recognitionCapture = func(recSource) (audioCapture, error) {
		made++
		return newFakeCapture(), nil
	}
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	if _, ok := tt.Find("Listen for a song"); ok {
		t.Fatal("the recognition entry showed off Windows")
	}
	a.startRecognition()
	if ensureSignal(&a.recognition.open).Get() || a.recognition.phase != recIdle || made != 0 {
		t.Fatalf("a round started off Windows: %+v", a.recognition)
	}
}
