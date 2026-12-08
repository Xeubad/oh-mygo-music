package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/ai"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

var testStagePalette = ai.StagePalette{Background: "#152333", Primary: "#fff5da", Secondary: "#a4c3d4", Accent: "#f8ba62"}

// 手动生成只请求一次；换歌或恢复封面后迟到的色板只能进入发起歌曲的缓存。
func TestStagePaletteMenuAndLateResult(t *testing.T) {
	type request struct {
		Messages []ai.Message    `json:"messages"`
		Tools    json.RawMessage `json:"tools"`
	}
	type response struct {
		status  int
		content string
	}
	requests := make(chan request, 4)
	replies := make(chan response, 4)
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		count.Add(1)
		requests <- req
		select {
		case reply := <-replies:
			w.WriteHeader(reply.status)
			json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": ai.Message{Role: "assistant", Content: reply.content}}}})
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	oldSecret := getAISecret
	getAISecret = func(string) ([]byte, error) { return []byte("fixture"), nil }
	defer func() { getAISecret = oldSecret }()
	a := newTestApp()
	posts := posts(a)
	a.settings.AIBaseURL, a.settings.AIModel, a.settings.AIWebProvider = server.URL, "fixture", "native"
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	track := song("same", "Evening Tide", "Wind")
	track.Source = "fake"
	a.pl.Cue([]music.Track{track})
	a.pl.SetLyrics(lyrics.Build("[00:01]风吹过", "[00:01]private translation"))
	a.pl.Seek(2 * time.Second)
	a.nowPlaying, a.npPane = true, paneStage
	tt := ui.NewTester(a.view, 900, 640)
	tt.Move(450, 320)
	settled(tt)
	if err := tt.Click("Stage Style"); err != nil {
		t.Fatal(err)
	}
	choose := func(label string) {
		t.Helper()
		if err := tt.Click("AI Stage"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	// 当前播放曲才联网：请求里带 web_search 工具，预分析不带。
	requestBody := func(web bool) map[string]string {
		t.Helper()
		select {
		case req := <-requests:
			if (len(req.Tools) > 0) != web || len(req.Messages) != 2 {
				t.Fatalf("unexpected model request %+v", req)
			}
			var data map[string]string
			if err := json.Unmarshal([]byte(req.Messages[1].Content), &data); err != nil {
				t.Fatal(err)
			}
			return data
		case <-time.After(3 * time.Second):
			t.Fatal("menu did not start request")
		}
		return nil
	}
	choose("Generate Stage")
	key := a.stageSong(a.pl.Current())
	a.generateStageConfig(a.pl.Current(), false)
	data := requestBody(true)
	if len(data) != 2 || data["title"] != track.Name || data["artist"] != "Wind" || count.Load() != 1 {
		t.Fatalf("unexpected first request %v, count %d", data, count.Load())
	}
	choose("Use Cover Colors")
	if a.stagePalette.jobs[key] == nil || a.stagePalette.jobs[key].useWhenReady {
		t.Fatal("cover selection did not cancel pending application")
	}
	other := track
	other.Source = "other"
	a.pl.Cue([]music.Track{other})
	configJSON, _ := json.Marshal(ai.StageConfig{
		StageTheme: ai.StageTheme{Dark: testStagePalette, Light: ai.StagePalette{Background: "#faf9f5", Primary: "#212a36", Secondary: "#485061", Accent: "#315486"}},
		Style:      "classic",
		Background: "latent",
		Beats:      "off",
		Reason:     "fixture",
	})
	replies <- response{200, string(configJSON)}
	until(t, posts, func() bool { return a.stagePalette.jobs[key] == nil })
	if a.resolveStageInk(a.pl.Current(), white).bg.A != 0 || !a.songStagePalette(key).Cover {
		t.Fatalf("late result: different source ink %+v, original entry %+v", a.resolveStageInk(a.pl.Current(), white), a.songStagePalette(key))
	}
	var restarted settings
	saved, err := os.ReadFile(a.settings.path)
	if err != nil || json.Unmarshal(saved, &restarted) != nil || restarted.SongStagePalettes[key.key].Colors != testStagePalette {
		t.Fatalf("missing saved palette: %v", err)
	}
	if strings.Contains(string(saved), "Evening Tide") || strings.Contains(string(saved), "private translation") {
		t.Fatal("cache leaked model input")
	}
	a.pl.Cue([]music.Track{track})
	a.pl.SetLyrics(lyrics.Build("[00:01]风吹过", "[00:01]private translation"))
	tt.Frame()
	choose("Use Saved Colors")
	if a.resolveStageInk(a.pl.Current(), white).bg.A != 255 || count.Load() != 1 {
		t.Fatal("offline reuse failed")
	}
	choose("Include Lyric Excerpt")
	choose("Regenerate Stage")
	data = requestBody(true)
	if data["excerpt"] != "风吹过" || len(data) != 3 {
		t.Fatalf("unexpected excerpt %v", data)
	}
	replies <- response{200, `{"background":"red"}`}
	until(t, posts, func() bool { return a.stagePalette.jobs[key] == nil })
	if a.toast != stagePaletteError(ai.ErrInvalidStageConfig) || a.songStagePalette(key).Colors != testStagePalette {
		t.Fatal("invalid result displaced the saved palette")
	}
	choose("Regenerate Stage")
	if data = requestBody(true); len(data) != 2 {
		t.Fatal("one-shot excerpt permission persisted")
	}
	replies <- response{429, ""}
	until(t, posts, func() bool { return a.stagePalette.jobs[key] == nil })
	if a.toast != T("Model rate limit reached. Try again later.") {
		t.Fatalf("rate limit feedback %q", a.toast)
	}
}

// 同色、极亮和极暗返回都要在最亮的合成背景上可读，存盘失败仍能在本次会话使用。
func TestStagePaletteContrastAndWriteFailure(t *testing.T) {
	long := lyrics.Build("[00:01]"+strings.Repeat("夜", 400), "")
	if got := stageExcerpt(long); got != strings.Repeat("夜", 300) {
		t.Fatal("excerpt exceeded 300 characters")
	}
	if got := stageExcerpt(lyrics.Build(strings.Repeat("[00:01]夜\n", 12), "")); strings.Count(got, "\n") != 7 {
		t.Fatal("excerpt exceeded eight lines")
	}
	for _, s := range []string{"#ffffff", "#000000", "#808080", "#05cc8d"} {
		ink := readableStageInk(ai.StagePalette{Background: s, Primary: s, Secondary: s, Accent: s})
		for _, bg := range []ui.Color{ink.bg, ink.bg.Alpha(.90).Over(white), ink.bg.Alpha(.90).Over(ui.RGB(0, 0, 0))} {
			for _, fg := range []ui.Color{ink.primary, ink.secondary, ink.accent} {
				if (stageLuminance(fg)+.05)/(stageLuminance(bg)+.05) < 4.5 {
					t.Fatalf("unreadable %s: %+v on %+v", s, fg, bg)
				}
			}
		}
	}
	a := newTestApp()
	a.settings.path = t.TempDir()
	tr := song("1", "a")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	key := a.stageSong(a.pl.Current())
	if err := a.storeStagePalette(key, songStagePalette{Version: 1, Colors: testStagePalette}); err == nil || a.resolveStageInk(a.pl.Current(), white).bg.A == 0 {
		t.Fatal("write failure discarded usable session colors")
	}
	if stagePaletteError(context.DeadlineExceeded) != T("Color request timed out. Try again.") || stagePaletteError(&ai.HTTPError{StatusCode: 401}) != T("Check the API key in AI settings.") {
		t.Fatal("failed requests lost actionable feedback")
	}
}

// 队列预分析不联网：只有当前播放曲的请求带 web_search 工具。
func TestStageAheadStaysOffline(t *testing.T) {
	type request struct {
		Messages []ai.Message    `json:"messages"`
		Tools    json.RawMessage `json:"tools"`
	}
	requests := make(chan request, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		requests <- req
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{}})
	}))
	defer server.Close()
	oldSecret := getAISecret
	getAISecret = func(string) ([]byte, error) { return []byte("fixture"), nil }
	defer func() { getAISecret = oldSecret }()
	a := newTestApp()
	posted := posts(a)
	a.settings.AIBaseURL, a.settings.AIModel, a.settings.AIWebProvider = server.URL, "fixture", "native"
	first, next := song("a", "Now"), song("b", "Next")
	first.Source, next.Source = "fake", "fake"
	a.pl.Cue([]music.Track{first, next})
	a.generateStageConfig(&next, true)
	select {
	case req := <-requests:
		if len(req.Tools) > 0 {
			t.Fatalf("queue analysis sent web search: %s", req.Tools)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("queue analysis did not start")
	}
	until(t, posted, func() bool { return a.stagePalette.jobs[a.stageSong(&next)] == nil })
}
