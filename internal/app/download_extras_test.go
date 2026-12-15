package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dhowden/tag"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 歌词开关控制同名输出，编号后仍能配对，标签写入不改变音频帧。
func TestDownloadExtrasFromSettings(t *testing.T) {
	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	frame := make([]byte, 417) // MPEG-1 Layer III，128 kbps，44.1 kHz 的静音帧。
	copy(frame, []byte{0xff, 0xfb, 0x90, 0x64})
	audio := bytes.Repeat(frame, 2)
	m4a, err := os.ReadFile(filepath.Join("..", "player", "testdata", "seek-aac.m4a"))
	if err != nil {
		t.Fatal(err)
	}
	const original = "[offset:20]\r\n[00:01.234]原词\r\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cover":
			_, _ = w.Write(cover.Bytes())
		case "/bad-cover":
			_, _ = w.Write(cover.Bytes()[:40])
		case "/broken":
			_, _ = io.WriteString(w, "original undecorated audio")
		case "/structured":
			_, _ = w.Write(m4a)
		default:
			_, _ = w.Write(audio)
		}
	}))
	defer server.Close()
	a := newTestApp()
	dir := t.TempDir()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.DownloadDirectory = dir
	a.settings.PromptDownload = false
	a.settings.LyricsOffsetMs = 2000
	ch := posts(a)
	fake(a).stream = func(id, _ string) (*music.Stream, error) {
		typ := "mp3"
		if id == "structured" {
			typ = "m4a"
		}
		return &music.Stream{URL: server.URL + "/" + id, Type: typ}, nil
	}
	fake(a).lyrics = func(id string) (*music.Lyrics, error) {
		switch id {
		case "structured":
			return &music.Lyrics{Lines: []music.LyricLine{{Start: 62005, Words: []music.LyricWord{{Text: "合"}, {Text: "成"}}}, {Start: 123, Text: "开头"}}}, nil
		case "broken":
			return nil, errors.New("synthetic lyrics failure")
		default:
			return &music.Lyrics{LRC: original}, nil
		}
	}
	withCover := song("original", "合成歌曲", "测试歌手")
	withCover.Album = music.Album{Name: "测试专辑", ImageURL: server.URL + "/cover"}
	a.download(withCover)
	until(t, ch, func() bool { return a.downloads.active == nil })
	if _, err := os.Stat(filepath.Join(dir, "测试歌手 - 合成歌曲.lrc")); !os.IsNotExist(err) {
		t.Fatalf("lyrics written with switch off: %v", err)
	}

	a.settingsPage = "downloads"
	tt := ui.NewTester(a.settingsView, 850, 850)
	settled(tt)
	clickSettingRole(t, tt, ui.RoleSwitch, "Save Lyrics With Downloads")
	var stored settings
	if err := json.Unmarshal(readDownloadOutput(t, filepath.Dir(a.settings.path), "settings.json"), &stored); err != nil {
		t.Fatal(err)
	}
	if !stored.DownloadLyrics {
		t.Fatal("lyrics switch was not persisted")
	}
	withoutCover := song("without-cover", "损坏封面", "测试歌手")
	withoutCover.Album = music.Album{Name: "保留文字", ImageURL: server.URL + "/bad-cover"}
	a.downloadBatch([]music.Track{withCover, withoutCover, song("structured", "逐行", "测试歌手"), song("broken", "保留原件", "测试歌手")})
	until(t, ch, func() bool { return !a.downloadPrompt.checking })
	a.confirmDownloadPrompt()
	until(t, ch, func() bool { return a.downloads.active == nil })
	for _, d := range a.downloads.tasks {
		if d.card.state != backgroundTaskSucceeded {
			t.Fatalf("%s: %s", d.track.Name, d.card.status)
		}
	}
	for _, tc := range []struct {
		stem, title, album string
		wantCover          bool
	}{
		{"测试歌手 - 合成歌曲 (2)", "合成歌曲", "测试专辑", true},
		{"测试歌手 - 损坏封面", "损坏封面", "保留文字", false},
	} {
		data := readDownloadOutput(t, dir, tc.stem+".mp3")
		m, err := tag.ReadFrom(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if m.Title() != tc.title || m.Artist() != "测试歌手" || m.Album() != tc.album || !bytes.HasSuffix(data, audio) {
			t.Errorf("changed audio or wrong tags for %s: %q, %q, %q", tc.stem, m.Title(), m.Artist(), m.Album())
		}
		if p := m.Picture(); tc.wantCover && (p == nil || !bytes.Equal(p.Data, cover.Bytes())) || !tc.wantCover && p != nil {
			t.Errorf("wrong cover for %s", tc.stem)
		}
	}
	for name, want := range map[string]string{
		"测试歌手 - 合成歌曲 (2).lrc": original,
		"测试歌手 - 逐行.lrc":       "[00:00.123]开头\n[01:02.005]合成\n",
		"测试歌手 - 逐行.m4a":       string(m4a),
		"测试歌手 - 保留原件.mp3":     "original undecorated audio",
	} {
		if got := readDownloadOutput(t, dir, name); string(got) != want {
			t.Errorf("unexpected output for %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "测试歌手 - 保留原件.lrc")); !os.IsNotExist(err) {
		t.Fatalf("unexpected failed LRC output: %v", err)
	}
	if parts, _ := filepath.Glob(filepath.Join(dir, ".mygo-download-*.part")); len(parts) != 0 {
		t.Fatalf("download left scratch files: %v", parts)
	}
}

// 在获取可选歌词时取消批量，能够中止请求且保留随后重试的正常输出。
func TestDownloadCancelDuringLyrics(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "audio") }))
	defer srv.Close()
	a := newTestApp()
	dir := t.TempDir()
	a.settings.DownloadDirectory, a.settings.PromptDownload, a.settings.DownloadLyrics = dir, false, true
	ch := posts(a)
	entered, canceled := make(chan struct{}), make(chan struct{})
	src := fake(a)
	src.stream = func(_, _ string) (*music.Stream, error) { return &music.Stream{URL: srv.URL, Type: "m4a"}, nil }
	src.lyricsCtx = func(ctx context.Context, _ string) (*music.Lyrics, error) {
		close(entered)
		<-ctx.Done()
		close(canceled)
		return nil, ctx.Err()
	}
	a.downloadBatch([]music.Track{song("one", "First"), song("two", "Second")})
	a.confirmDownloadPrompt()
	for _, signal := range []<-chan struct{}{entered, canceled} {
		select {
		case <-signal:
		case <-time.After(3 * time.Second):
			t.Fatal("optional lyrics request did not start or stop")
		}
		if signal == entered {
			a.cancelAllDownloads()
		}
	}
	if a.downloads.tasks[0].card.state != backgroundTaskCanceled || a.downloads.tasks[1].card.state != backgroundTaskCanceled {
		t.Fatal("cancel did not cancel the whole batch")
	}
	if _, err := os.Stat(filepath.Join(dir, "First.m4a")); !os.IsNotExist(err) {
		t.Fatalf("canceled audio published: %v", err)
	}
	src.lyricsCtx = nil
	src.lyrics = func(_ string) (*music.Lyrics, error) { return &music.Lyrics{LRC: "[00:01.000]Retry"}, nil }
	a.downloads.tasks[0].card.retry()
	until(t, ch, func() bool { return a.downloads.active == nil })
	if got := readDownloadOutput(t, dir, "First.lrc"); string(got) != "[00:01.000]Retry" {
		t.Fatalf("wrong retried lyrics: %q", got)
	}
}

// 固定目标已有同名歌词时，下载避让到新 stem；音频发布失败不会改动旧配对。
func TestFixedDownloadDoesNotKeepStaleLyrics(t *testing.T) {
	testFixedDownloadKeepsLyrics(t, nil)
}

func testFixedDownloadKeepsLyrics(t *testing.T, lockLyrics func(*testing.T, string)) {
	t.Helper()
	const oldLyrics = "[00:01.000]Song A"
	for _, tc := range []struct {
		name, audio string
		lyrics      *music.Lyrics
		wantLRC     string
		wantState   backgroundTaskState
	}{
		{name: "lyrics unavailable", wantState: backgroundTaskSucceeded},
		{name: "new lyrics", lyrics: &music.Lyrics{LRC: "[00:01.000]Song B"}, wantLRC: "[00:01.000]Song B", wantState: backgroundTaskSucceeded},
		{name: "audio target exists", audio: "Song A audio", lyrics: &music.Lyrics{LRC: "[00:01.000]Song B"}, wantState: backgroundTaskFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "Song B audio") }))
			defer srv.Close()
			dir := t.TempDir()
			lrcPath := filepath.Join(dir, "X.lrc")
			if err := os.WriteFile(lrcPath, []byte(oldLyrics), 0o600); err != nil {
				t.Fatal(err)
			}
			if lockLyrics != nil {
				lockLyrics(t, lrcPath)
			}
			a := newTestApp()
			a.settings.DownloadDirectory, a.settings.PromptDownload, a.settings.DownloadLyrics = dir, true, true
			ch := posts(a)
			src := fake(a)
			src.stream = func(_, _ string) (*music.Stream, error) { return &music.Stream{URL: srv.URL, Type: "m4a"}, nil }
			src.lyrics = func(string) (*music.Lyrics, error) { return tc.lyrics, nil }
			if tc.audio != "" {
				if err := os.WriteFile(filepath.Join(dir, "X.m4a"), []byte(tc.audio), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			a.download(song("two", "Song B"))
			a.downloadPrompt.fileName = "X"
			a.confirmDownloadPrompt()
			until(t, ch, func() bool { return a.downloads.active == nil })
			if len(a.downloads.tasks) != 1 {
				t.Fatal("download was not queued")
			}
			if state := a.downloads.tasks[0].card.state; state != tc.wantState {
				t.Fatalf("state=%v, want %v", state, tc.wantState)
			}
			if got := readDownloadOutput(t, dir, "X.lrc"); string(got) != oldLyrics {
				t.Fatalf("old lyrics changed: %q", got)
			}
			if tc.wantState == backgroundTaskFailed {
				if got := readDownloadOutput(t, dir, "X.m4a"); string(got) != tc.audio {
					t.Fatalf("existing audio changed: %q", got)
				}
				if _, err := os.Lstat(filepath.Join(dir, "X (2).m4a")); !os.IsNotExist(err) {
					t.Fatalf("fixed target failure left numbered audio: %v", err)
				}
				return
			}
			if _, err := os.Lstat(filepath.Join(dir, "X.m4a")); !os.IsNotExist(err) {
				t.Fatalf("new audio occupied the old lyrics stem: %v", err)
			}
			if got := a.downloads.tasks[0].path; filepath.Base(got) != "X (2).m4a" {
				t.Fatalf("saved path=%q, want numbered audio", got)
			}
			if got := readDownloadOutput(t, dir, "X (2).m4a"); string(got) != "Song B audio" {
				t.Fatalf("wrong audio: %q", got)
			}
			newLyrics, err := os.ReadFile(filepath.Join(dir, "X (2).lrc"))
			if tc.wantLRC == "" {
				if !os.IsNotExist(err) {
					t.Fatalf("unexpected numbered LRC: %q, %v", newLyrics, err)
				}
			} else if err != nil || string(newLyrics) != tc.wantLRC {
				t.Fatalf("new lyrics=%q, %v; want %q", newLyrics, err, tc.wantLRC)
			}
		})
	}
}

// 音频链接失败时不发布歌词，歌词链接失败时撤销新音频，两个分支都保留已有文件。
func TestDownloadPublishFailureKeepsExistingFiles(t *testing.T) {
	for _, blocked := range []string{"X.m4a", "X.lrc"} {
		t.Run(blocked, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range map[string]string{blocked: "existing data", "audio.part": "new audio", "lyrics.part": "new lyrics"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err := publishDownloadFiles(filepath.Join(dir, "X.m4a"), filepath.Join(dir, "audio.part"), "", filepath.Join(dir, "lyrics.part"))
			if !errors.Is(err, errDownloadKept) {
				t.Fatalf("publish = %v, want a name conflict", err)
			}
			if got := readDownloadOutput(t, dir, blocked); string(got) != "existing data" {
				t.Fatalf("existing file changed: %q", got)
			}
			unpublished := "X.lrc"
			if blocked == unpublished {
				unpublished = "X.m4a"
			}
			if _, err := os.Lstat(filepath.Join(dir, unpublished)); !os.IsNotExist(err) {
				t.Fatalf("failed publish left %s: %v", unpublished, err)
			}
		})
	}
}

// 历史恢复保留专辑封面地址，重试下载仍能把有效图片写入音频标签。
func TestRestoredDownloadKeepsAlbumCover(t *testing.T) {
	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	frame := make([]byte, 417)
	copy(frame, []byte{0xff, 0xfb, 0x90, 0x64})
	audio := bytes.Repeat(frame, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cover" {
			_, _ = w.Write(cover.Bytes())
			return
		}
		_, _ = w.Write(audio)
	}))
	defer server.Close()
	dir := t.TempDir()
	historyPath := filepath.Join(dir, "downloads.json")
	originalHistoryPath := downloadHistoryPath
	downloadHistoryPath = func() string { return historyPath }
	defer func() { downloadHistoryPath = originalHistoryPath }()
	a := newTestApp()
	a.downloads.history = true
	a.attachDownload(&downloadTask{
		track:   music.Track{ID: "restored", Source: "fake", Name: "Recovered", Album: music.Album{Name: "Album", ImageURL: server.URL + "/cover"}},
		artists: "Artist", dir: dir, baseName: "Recovered", quality: "high",
	})
	a.saveDownloads()
	b := newTestApp()
	ch := posts(b)
	src := fake(b)
	src.stream = func(_, _ string) (*music.Stream, error) {
		return &music.Stream{URL: server.URL + "/audio", Type: "mp3"}, nil
	}
	b.restoreDownloads()
	if len(b.downloads.tasks) != 1 || b.downloads.tasks[0].track.Album.ImageURL != server.URL+"/cover" {
		t.Fatalf("restored cover URL=%q", b.downloads.tasks[0].track.Album.ImageURL)
	}
	b.downloads.tasks[0].card.retry()
	until(t, ch, func() bool { return b.downloads.active == nil })
	if _, err := os.Stat(filepath.Join(dir, "Recovered.mp3")); err != nil {
		t.Fatal(err)
	}
	m, err := tag.ReadFrom(bytes.NewReader(readDownloadOutput(t, dir, "Recovered.mp3")))
	if err != nil {
		t.Fatal(err)
	}
	if p := m.Picture(); p == nil || !bytes.Equal(p.Data, cover.Bytes()) {
		t.Fatal("restored album cover was not written to the downloaded audio")
	}
}

func readDownloadOutput(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
