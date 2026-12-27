package app

import (
	"bytes"
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"io"
	"mygo-music/internal/lyrics"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// 发布后重新勾选摘句应刷新图片，不能沿用旧图或改掉已发布的试听区间和二维码。
func TestShareEditExcerptKeepsPublishedClip(t *testing.T) {
	a := newTestApp()
	posted := posts(a)
	d := &shareDraft{open: ui.NewSignal(true), track: song("clip", "Night"), onlineID: "original", onlineURL: "https://share.example/s/original", onlineMode: "clip", onlineQuality: "high", cardOnline: true, timingReliable: true, clipStart: time.Second, clipEnd: 31 * time.Second, selected: map[int]bool{0: true}, lines: []lyrics.Line{{Text: "First", AtSource: true, At: time.Second, End: 5 * time.Second}, {Text: "Second", AtSource: true, At: 6 * time.Second, End: 10 * time.Second}}}
	a.sharing = d
	d.metadata = &shareMetadata{Mode: "clip", Quality: "high", ClipStartMs: 1000, ClipEndMs: 31000}
	tt := ui.NewTester(func() { a.pal = paletteFor(ui.Current().Theme()); a.shareDialog() }, 1200, 850)
	a.requestShareRender()
	until(t, posted, func() bool { tt.Frame(); return len(d.png) > 0 })
	before := d.png
	if err := tt.Click("Select lyric 2"); err != nil {
		t.Fatal(err)
	}
	until(t, posted, func() bool { tt.Frame(); return len(d.png) > 0 })
	if d.clipStart != time.Second || d.clipEnd != 31*time.Second || d.pngURL != d.onlineURL || bytes.Equal(d.png, before) {
		t.Fatalf("after editing: clip=%v..%v URL=%q old image=%t", d.clipStart, d.clipEnd, d.pngURL, bytes.Equal(d.png, before))
	}
	assertCardListeningQR(t, d.png, d.onlineURL)
}

// 从列表按 ID 恢复旧片段，仅在手动更新时写入展示内容，不请求音频或重算剪辑。
func TestShareEditExistingLink(t *testing.T) {
	a := newTestApp()
	posted := posts(a)
	const origin = "https://share.example"
	a.settings.ShareServerURL = origin
	a.shareTokens.remember(shareTokenKey(origin), shareTokenEntry{value: "fixture"})
	a.shareList = []shareListItem{{ID: "old", Status: "ready", Title: "Song", URL: origin + "/s/old"}}
	var requests atomic.Int32
	old := defaultShareHTTPClient
	defer func() { defaultShareHTTPClient = old }()
	defaultShareHTTPClient = func() *http.Client {
		return &http.Client{Transport: shareRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			requests.Add(1)
			if r.Method == "GET" && r.URL.Path == "/api/shares/old" {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"old","url":"https://share.example/s/old","status":"ready"}`))}, nil
			}
			if r.URL.Path != "/api/shares/old/edit" || r.Header.Get("Origin") != origin || r.Header.Get("Authorization") != "Bearer fixture" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			m := shareMetadata{Mode: "clip", SourceID: "fake", TrackID: "test", Title: "Song", Template: "minimal", Quality: "high", DurationMs: 90000, ClipStartMs: 1000, ClipEndMs: 31000, StageWaveStyle: "prism", Lyrics: []shareLyricLine{{Text: "Hello", Translation: "你好", AtMs: 1000, EndMs: 4000, StageEndMs: 3100}}, SelectedLineIndexes: []int{0}}
			rev := "first"
			if r.Method == "PUT" {
				var body struct {
					Revision string
					Metadata shareMetadata
					Cover    []byte
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				m = body.Metadata
				if body.Revision != "first" || m.Template != "vinyl" || m.ClipStartMs != 1000 || m.ClipEndMs != 31000 || len(m.Lyrics) != 1 || m.Lyrics[0].StageEndMs != 3100 || m.StageWaveStyle != "prism" || len(body.Cover) != 0 {
					t.Errorf("bad edit: %+v", body)
				}
				rev = "second"
			}
			data, _ := json.Marshal(map[string]any{"metadata": m, "revision": rev, "id": "old", "url": origin + "/s/old"})
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
		})}
	}
	tt := ui.NewTester(func() { a.settingsView(); a.shareDialog() }, 1200, 850)
	tt.Frame()
	if err := tt.Click("Online Sharing"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("My Shares")
	settled(tt)
	if err := tt.Click("Edit Song"); err != nil {
		t.Fatal(err)
	}
	until(t, posted, func() bool { tt.Frame(); return a.sharing != nil && len(a.sharing.png) > 0 })
	d := a.sharing
	chooseShareMenuItem(t, tt, "Card Template", "Vinyl")
	until(t, posted, func() bool { tt.Frame(); return len(d.png) > 0 })
	if requests.Load() != 1 || d.pngURL != origin+"/s/old" {
		t.Fatal("unpublished preview contacted server or lost original QR")
	}
	assertCardListeningQR(t, d.png, origin+"/s/old")
	var copied string
	previous := copyText
	defer func() { copyText = previous }()
	copyText = func(text string) error { copied = text; return nil }
	if err := tt.Click("Copy Listen Link"); err != nil {
		t.Fatal(err)
	}
	until(t, posted, func() bool { tt.Frame(); return !d.exporting && !d.onlinePublishing })
	if d.onlinePublishing || copied != origin+"/s/old" {
		t.Fatal("copying an edited card created a new link or changed the original")
	}
	if err := tt.Click("Update Original Link"); err != nil {
		t.Fatal(err)
	}
	until(t, posted, func() bool { tt.Frame(); return !d.onlinePublishing })
	if requests.Load() != 3 || d.editRevision != "second" || !a.onlineLinkMatchesDraft(d) {
		t.Fatalf("unexpected edit result: %d requests, %q, %v", requests.Load(), d.status, d.onlineError)
	}
	if a.settings.CardTemplate != "" || a.settings.CardSquare {
		t.Fatalf("editing an existing link polluted global card defaults: template=%q square=%v", a.settings.CardTemplate, a.settings.CardSquare)
	}
}

// 编辑已发布分享时，勾选歌词和切换卡片尺寸都会标记为未同步，使「更新原链接」可点，且不污染全局设置。
func TestShareEditLyricsAndSizeEnableUpdate(t *testing.T) {
	a := newTestApp()
	posted := posts(a)
	const origin = "https://share.example"
	a.settings.ShareServerURL = origin
	d := &shareDraft{
		open: ui.NewSignal(true), track: song("edit", "Night"),
		onlineID: "existing", onlineURL: origin + "/s/existing", editRevision: "rev1", publishedOrigin: origin,
		onlineMode: "full", onlineQuality: "high", cardOnline: true,
		selected: map[int]bool{0: true},
		lines:    []lyrics.Line{{Text: "First"}, {Text: "Second"}},
		metadata: &shareMetadata{Mode: "full", Quality: "high", Template: "minimal"},
	}
	a.sharing = d
	tt := ui.NewTester(func() { a.pal = paletteFor(ui.Current().Theme()); a.shareDialog() }, 1200, 850)
	a.requestShareRender()
	until(t, posted, func() bool { tt.Frame(); return len(d.png) > 0 })
	if !a.onlineLinkMatchesDraft(d) {
		t.Fatal("freshly loaded published draft should match published revision")
	}
	if err := tt.Click("Select lyric 2"); err != nil {
		t.Fatal(err)
	}
	until(t, posted, func() bool { tt.Frame(); return len(d.png) > 0 })
	if a.onlineLinkMatchesDraft(d) {
		t.Fatal("toggling lyric selection did not mark published draft dirty")
	}
	d.onlinePublishedRevision = d.onlineRevision
	tt.Frame()
	chooseShareMenuItem(t, tt, "Card Size", "Square (1:1)")
	until(t, posted, func() bool { tt.Frame(); return len(d.png) > 0 })
	if a.onlineLinkMatchesDraft(d) {
		t.Fatal("changing card size did not mark published draft dirty")
	}
	if a.settings.CardSquare {
		t.Fatal("editing an existing share polluted global CardSquare setting")
	}
}
