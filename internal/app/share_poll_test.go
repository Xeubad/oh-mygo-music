package app

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"mygo-music/internal/music"
)

// 固定等 750ms 才查状态曾拖慢已就绪的代下；短任务应尽快拿到链接，长任务不能一直高频查询。
func TestSharePollLatency(t *testing.T) {
	for _, tc := range []struct {
		readyAfter, maxLag time.Duration
		maxPolls           int
	}{
		{0, 250 * time.Millisecond, 1},
		{6 * time.Second, 750 * time.Millisecond, 10}, // 8 次常规检查 + 2 次提前检查。
	} {
		t.Run(tc.readyAfter.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := newTestApp()
				a.settings.ShareServerURL = "https://share.example"
				a.shareTokens.remember(shareTokenKey(a.settings.ShareServerURL), shareTokenEntry{value: "test"})
				fake(a).stream = func(string, string) (*music.Stream, error) {
					return &music.Stream{URL: "https://cdn.example/song.wav", Type: "wav"}, nil
				}
				posted := posts(a)
				draft := &shareDraft{loading: true, onlineMode: "full", onlineQuality: "high",
					track: music.Track{ID: "fixture", Source: "fake", Name: "Fixture", Duration: 12000}}
				start := time.Now()
				polls := 0
				transport := shareRoundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.Body != nil {
						defer r.Body.Close()
					}
					status, body := http.StatusOK, `{"id":"song","status":"fetching"}`
					switch r.Method + " " + r.URL.Path {
					case "POST /api/shares/reuse":
						status, body = http.StatusNoContent, ""
					case "POST /api/shares":
						status = http.StatusCreated
					case "GET /api/shares/song":
						polls++
						if polls > tc.maxPolls {
							status = http.StatusTooManyRequests
						} else if time.Since(start) >= tc.readyAfter {
							body = `{"id":"song","status":"ready","url":"https://share.example/s/song"}`
						}
					default:
						status = http.StatusBadRequest
					}
					return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
				})
				previous := defaultShareHTTPClient
				defaultShareHTTPClient = func() *http.Client { return &http.Client{Transport: transport} }
				defer func() { defaultShareHTTPClient = previous }()

				a.publishOnlineShare(draft)
				for draft.onlinePublishing {
					(<-posted)()
				}
				if draft.onlineError != nil || draft.onlineURL != "https://share.example/s/song" {
					t.Fatalf("link = %q, err = %v", draft.onlineURL, draft.onlineError)
				}
				if lag := time.Since(start) - tc.readyAfter; lag > tc.maxLag {
					t.Fatalf("ready link delayed by %v after %d polls", lag, polls)
				}
			})
		})
	}
}
