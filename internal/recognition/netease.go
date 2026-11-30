package recognition

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The match endpoint is the one NetEase's own browser extension uses. It is
// not a documented API: the client sends the fingerprint the extension would,
// with no account and no cookies, and treats any unexpected answer as a
// service failure rather than as "no match".
const (
	matchURL = "https://interface.music.163.com/api/music/audio/match"
	// The extension's origin and user agent, as the Android app sends them.
	// They identify the protocol, not the listener.
	matchOrigin    = "chrome-extension://pgphbbekcgpfaekhcbjamjjkegcclhhd"
	matchUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"

	// Limits on what is sent and read. A fingerprint of 3 seconds is a few
	// hundred bytes; these bounds only keep a broken answer from growing
	// without end.
	maxRawdata  = 256 << 10
	maxResponse = 1 << 20
	// How long the service gets in all, unless the caller says otherwise.
	requestTimeout = 15 * time.Second
)

// Client asks the match service what a fingerprint is. It holds no cookies,
// no credentials, and never follows a redirect: the fingerprint goes to the
// one address it is meant for.
type Client struct {
	http     *http.Client
	endpoint string
	now      func() time.Time
	uuid     func() string
}

// NewClient returns a client for the match service.
func NewClient() *Client {
	return &Client{
		http: &http.Client{
			Timeout: requestTimeout,
			// 指纹不能跟随重定向发往别处。
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		endpoint: matchURL,
		now:      time.Now,
		uuid:     newUUID,
	}
}

// newUUID returns a random version 4 UUID, as the service's sessionId field.
func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// rand.Read only fails when the system's source does: a session ID
		// that repeats is worse than none, but there is nothing better here.
		return "00000000-0000-4000-8000-000000000000"
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// Recognize returns the songs the service matched the fingerprint to, at
// most limit of them, in the order it ranked them. ErrNoMatch means it
// answered and knew none; every other error means the question itself failed.
func (c *Client) Recognize(ctx context.Context, rawdata string, duration int, limit int) ([]Candidate, error) {
	if rawdata == "" || len(rawdata) > maxRawdata {
		return nil, fmt.Errorf("recognition: fingerprint length %d out of range", len(rawdata))
	}
	if duration <= 0 || duration > 16 {
		return nil, fmt.Errorf("recognition: bad duration %d", duration)
	}
	form := url.Values{
		"sessionId":     {c.uuid()},
		"algorithmCode": {"shazam_v2"},
		"duration":      {fmt.Sprint(duration)},
		"rawdata":       {rawdata},
		"times":         {"2"},
		"decrypt":       {"1"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", matchOrigin)
	req.Header.Set("User-Agent", matchUserAgent)
	// No Cookie, no Authorization: the request carries the fingerprint and
	// what the protocol needs, and nothing of the listener's.
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("recognition: service answered %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxResponse {
		return nil, errors.New("recognition: response too large")
	}
	return parseMatch(body, limit)
}

// parseMatch reads the extension protocol's answer. A body that is not the
// shape of an answer is a protocol failure, not a no-match.
func parseMatch(body []byte, limit int) ([]Candidate, error) {
	var root struct {
		Code int `json:"code"`
		Data *struct {
			Result []struct {
				Song struct {
					ID      json.RawMessage `json:"id"`
					Name    string          `json:"name"`
					Artists []struct {
						Name string `json:"name"`
					} `json:"artists"`
					Album struct {
						Name string `json:"name"`
					} `json:"album"`
					Duration int64 `json:"duration"`
				} `json:"song"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("recognition: bad response: %w", err)
	}
	if root.Code != 0 && root.Code != 200 {
		return nil, fmt.Errorf("recognition: service error %d", root.Code)
	}
	if root.Data == nil {
		return nil, errors.New("recognition: response has no data")
	}
	var out []Candidate
	seen := map[string]bool{}
	for _, r := range root.Data.Result {
		id := rawID(r.Song.ID)
		name := strings.TrimSpace(r.Song.Name)
		if id == "" || name == "" || seen[id] {
			continue
		}
		// 首期只认同一服务的相同 ID：同名不同版本是服务返还的真实条目。
		seen[id] = true
		cand := Candidate{
			Service:    Service,
			ID:         id,
			Name:       name,
			Album:      strings.TrimSpace(r.Song.Album.Name),
			DurationMS: r.Song.Duration,
		}
		for _, a := range r.Song.Artists {
			if name := strings.TrimSpace(a.Name); name != "" {
				cand.Artists = append(cand.Artists, name)
			}
		}
		out = append(out, cand)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	if len(out) == 0 {
		return nil, ErrNoMatch
	}
	return out, nil
}

// rawID reads an ID the service may encode as a JSON string or as a number.
func rawID(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		return n.String()
	}
	return ""
}

// DecodeBase64 is what a page sends a PCM chunk as, for the fingerprint.
func DecodeBase64(s string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("recognition: bad chunk: %w", err)
	}
	return b, nil
}
