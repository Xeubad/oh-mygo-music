package recognition

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// The request is the extension protocol's: a form POST with the fingerprint
// and its duration, no cookies, and no audio.
func TestRecognizeSendsOnlyTheFingerprint(t *testing.T) {
	var got *http.Request
	var gotForm url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		r.ParseForm()
		gotForm = r.PostForm
		io.WriteString(w, `{"code":200,"data":{"result":[]}}`)
	}))
	defer srv.Close()
	c := NewClient()
	c.endpoint = srv.URL
	c.uuid = func() string { return "fixed-session" }

	const fingerprint = "AAAA"
	if _, err := c.Recognize(context.Background(), fingerprint, 3, 3); !errors.Is(err, ErrNoMatch) {
		t.Fatalf("err = %v, want ErrNoMatch", err)
	}
	if got.Method != http.MethodPost {
		t.Errorf("method = %s", got.Method)
	}
	if ct := got.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
		t.Errorf("content type = %q", ct)
	}
	if got.Header.Get("Origin") != matchOrigin {
		t.Errorf("origin = %q", got.Header.Get("Origin"))
	}
	if got.Header.Get("User-Agent") != matchUserAgent {
		t.Errorf("user agent = %q", got.Header.Get("User-Agent"))
	}
	if cookie := got.Header.Get("Cookie"); cookie != "" {
		t.Errorf("sent a cookie: %q", cookie)
	}
	if auth := got.Header.Get("Authorization"); auth != "" {
		t.Errorf("sent authorization: %q", auth)
	}
	want := map[string]string{
		"sessionId":     c.uuid(),
		"algorithmCode": "shazam_v2",
		"duration":      "3",
		"rawdata":       fingerprint,
		"times":         "2",
		"decrypt":       "1",
	}
	for k, v := range want {
		if gotForm.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, gotForm.Get(k), v)
		}
	}
	if len(gotForm) != len(want) {
		t.Errorf("form has %d fields, want %d: %v", len(gotForm), len(want), gotForm)
	}
}

// The answer's songs become candidates in the order the service ranked them,
// with IDs read whether they are numbers or strings, and each ID kept once.
func TestParseMatchCandidates(t *testing.T) {
	body := []byte(`{"code":200,"data":{"result":[
		{"song":{"id":123,"name":" First ","artists":[{"name":"A"},{"name":"B"}],"album":{"name":"Album"},"duration":200000}},
		{"song":{"id":"123","name":"Duplicate"}},
		{"song":{"id":"456","name":"Second","artists":[{"name":"C"}],"duration":1000}},
		{"song":{"id":"","name":"No id"}},
		{"song":{"id":"789","name":" "}}
	]}}`)
	cands, err := parseMatch(body, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 2 {
		t.Fatalf("got %d candidates: %+v", len(cands), cands)
	}
	if cands[0].ID != "123" || cands[0].Name != "First" || cands[0].Album != "Album" || cands[0].DurationMS != 200000 {
		t.Errorf("first = %+v", cands[0])
	}
	if strings.Join(cands[0].Artists, ",") != "A,B" {
		t.Errorf("artists = %v", cands[0].Artists)
	}
	if cands[0].Service != Service {
		t.Errorf("service = %q", cands[0].Service)
	}
	if cands[1].ID != "456" || cands[1].Name != "Second" {
		t.Errorf("second = %+v", cands[1])
	}
}

// An answer with no songs is a no-match; one that is not an answer is a
// failure, and the two must not be told apart wrongly in the panel.
func TestParseMatchFailures(t *testing.T) {
	cases := []struct {
		name string
		body string
		want error
	}{
		{"empty results", `{"code":200,"data":{"result":[]}}`, ErrNoMatch},
		{"only unusable songs", `{"code":200,"data":{"result":[{"song":{"name":"No id"}}]}}`, ErrNoMatch},
		{"no data", `{"code":200}`, nil},
		{"service code", `{"code":400,"message":"bad"}`, nil},
		{"not json", `<html>nope</html>`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseMatch([]byte(tc.body), 3)
			if err == nil {
				t.Fatal("accepted")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.name == "not json" && errors.Is(err, ErrNoMatch) {
				t.Fatal("malformed answer reported as no match")
			}
		})
	}
}

// A failure to ask, or an answer that is too large, is an error rather than
// an empty result.
func TestRecognizeErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "busy", http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c := NewClient()
	c.endpoint = srv.URL
	if _, err := c.Recognize(context.Background(), "AAAA", 3, 3); err == nil || errors.Is(err, ErrNoMatch) {
		t.Fatalf("429 became %v", err)
	}

	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(make([]byte, maxResponse+1))
	}))
	defer big.Close()
	c.endpoint = big.URL
	if _, err := c.Recognize(context.Background(), "AAAA", 3, 3); err == nil || errors.Is(err, ErrNoMatch) {
		t.Fatalf("oversized answer became %v", err)
	}

	c.endpoint = srv.URL
	for _, bad := range []struct {
		rawdata  string
		duration int
	}{
		{"", 3},
		{strings.Repeat("A", maxRawdata+1), 3},
		{"AAAA", 0},
	} {
		if _, err := c.Recognize(context.Background(), bad.rawdata, bad.duration, 3); err == nil {
			t.Fatalf("accepted %d bytes, duration %d", len(bad.rawdata), bad.duration)
		}
	}
}

// The fingerprint is not sent anywhere else: a redirect is answered as a
// failure, not followed.
func TestRecognizeDoesNotFollowRedirects(t *testing.T) {
	var followed bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		followed = true
		io.WriteString(w, `{"code":200,"data":{"result":[]}}`)
	}))
	defer elsewhere.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	c := NewClient()
	c.endpoint = srv.URL
	if _, err := c.Recognize(context.Background(), "AAAA", 3, 3); err == nil {
		t.Fatal("redirect accepted")
	}
	if followed {
		t.Fatal("followed the redirect")
	}
}

// A cancelled round stops asking instead of waiting for the service.
func TestRecognizeHonoursCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer srv.Close()
	c := NewClient()
	c.endpoint = srv.URL
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Recognize(ctx, "AAAA", 3, 3); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
