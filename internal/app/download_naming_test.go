package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// 手填音频后缀不覆盖实际格式，Windows 设备名和非法字符不能直接进入文件路径。
func TestDownloadSafeNames(t *testing.T) {
	for input, want := range map[string]string{
		"CON.MP3": "_CON", "lpt².alt.flac": "_lpt².alt", "aux .m4a": "_aux",
		"a:/b\\c|d?e*<>\"\x01.wav": "a__b_c_d_e_____", "a.live": "a.live", "...": "",
	} {
		if got := customDownloadName(input); got != want {
			t.Errorf("customDownloadName(%q) = %q, want %q", input, got, want)
		}
	}
	if got := downloadBaseName("LPT1.demo", "", "invalid"); got != "_LPT1.demo" {
		t.Errorf("default name = %q", got)
	}
	if got := downloadBaseName(strings.Repeat("乐", 100), "", ""); len(got) > 200 || !utf8.ValidString(got) {
		t.Errorf("long Unicode name was cut unsafely: %q", got)
	}
}

// 自动编号遇到发布瞬间出现的冲突时会继续找空名称，且不会占用已有歌词或其他音质的文件名。
func TestNumberedDownloadKeepsLateConflicts(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"Track.lrc", "Track (2).flac"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	part := filepath.Join(dir, "audio.part")
	if err := os.WriteFile(part, []byte("new audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := publishNumberedDownload(context.Background(), filepath.Join(dir, "Track.mp3"), false, func(path string) error {
		if filepath.Base(path) == "Track (3).mp3" {
			if err := os.WriteFile(path, []byte("late file"), 0o600); err != nil {
				return err
			}
		}
		return os.Link(part, path)
	})
	if err != nil || filepath.Base(path) != "Track (4).mp3" {
		t.Fatalf("published %q, %v", path, err)
	}
	for name, want := range map[string]string{"Track (3).mp3": "late file", "Track (4).mp3": "new audio"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
			t.Errorf("%s = %q, %v", name, data, err)
		}
	}
}

// 单曲手填与批量自动命名同时下载时，会保留已有的跨格式配对并各自保存正确歌词。
func TestDownloadConcurrentSingleAndBatchKeepExistingPair(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.URL.Path)
	}))
	defer srv.Close()
	dir := t.TempDir()
	oldAudio, oldLyrics := "X.mp3", "X.lrc"
	if runtime.GOOS == "windows" {
		oldAudio, oldLyrics = "x.MP3", "x.LrC"
	}
	for name, content := range map[string]string{oldAudio: "original mp3", oldLyrics: "[00:01.000]original"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	ready, release := make(chan string, 2), make(chan struct{})
	// 两个下载中心各有自己的队列，让它们都到达歌词阶段再放行发布。
	newDownloader := func(format string, prompt bool) (*app, chan func()) {
		a := newTestApp()
		a.settings.DownloadDirectory, a.settings.DownloadLyrics, a.settings.PromptDownload = dir, true, prompt
		a.settings.DownloadName = downloadNameTitleOnly
		fake(a).stream = func(id, _ string) (*music.Stream, error) {
			return &music.Stream{URL: srv.URL + "/" + id, Type: format}, nil
		}
		fake(a).lyricsCtx = func(ctx context.Context, id string) (*music.Lyrics, error) {
			ready <- id
			select {
			case <-release:
				return &music.Lyrics{LRC: "[00:01.000]" + id}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return a, posts(a)
	}
	single, singlePosts := newDownloader("flac", true)
	batch, batchPosts := newDownloader("m4a", false)
	single.download(song("single", "Single song"))
	single.downloadPrompt.fileName = "X.flac"
	single.confirmDownloadPrompt()
	batch.downloadBatch([]music.Track{song("batch", "X")})
	batch.confirmDownloadPrompt()
	defer func() {
		// 断言提前失败也要结束等待歌词的协程，避免干扰后续测试。
		for _, a := range []*app{single, batch} {
			if attempt := a.downloads.attempt; attempt != nil {
				attempt.cancel()
			}
		}
	}()
	if s, b := single.downloads.active, batch.downloads.active; s == nil || b == nil || s.tempPart == "" || s.tempPart == b.tempPart {
		t.Fatal("concurrent downloads did not reserve distinct temporary names")
	}
	wait(t, ready, "the first concurrent download's lyrics")
	wait(t, ready, "the second concurrent download's lyrics")
	close(release)
	until(t, singlePosts, func() bool { return single.downloads.active == nil })
	until(t, batchPosts, func() bool { return batch.downloads.active == nil })

	stems := map[string]bool{"X (2)": true, "X (3)": true}
	for _, a := range []*app{single, batch} {
		d := a.downloads.tasks[0]
		if d.card.state != backgroundTaskSucceeded {
			t.Fatalf("%s: %s", d.track.ID, d.card.status)
		}
		name := filepath.Base(d.path)
		ext := filepath.Ext(name)
		if want := map[string]string{"single": ".flac", "batch": ".m4a"}[d.track.ID]; ext != want {
			t.Fatalf("%s extension = %q, want %q", d.track.ID, ext, want)
		}
		stem := strings.TrimSuffix(name, ext)
		if !stems[stem] {
			t.Fatalf("%s used occupied or unexpected stem %q", d.track.ID, stem)
		}
		delete(stems, stem)
		if got := readDownloadOutput(t, dir, filepath.Base(d.path)); string(got) != "/"+d.track.ID {
			t.Fatalf("%s audio = %q", d.track.ID, got)
		}
		if got := readDownloadOutput(t, dir, stem+".lrc"); string(got) != "[00:01.000]"+d.track.ID {
			t.Fatalf("%s lyrics = %q", d.track.ID, got)
		}
	}
	if got := readDownloadOutput(t, dir, oldAudio); string(got) != "original mp3" {
		t.Fatalf("existing audio changed: %q", got)
	}
	if got := readDownloadOutput(t, dir, oldLyrics); string(got) != "[00:01.000]original" {
		t.Fatalf("existing lyrics changed: %q", got)
	}
}

// 在设置切换命名后，单曲弹窗和静默批量共用该选择，且同名歌曲都能保存。
func TestDownloadNamingSettingsApplyToSingleAndBatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.URL.Path)
	}))
	defer srv.Close()
	dir := t.TempDir()
	a := newTestApp()
	a.settings.DownloadDirectory = dir
	ch := posts(a)
	fake(a).stream = func(id, _ string) (*music.Stream, error) {
		return &music.Stream{URL: srv.URL + "/" + id, Type: "M4A"}, nil
	}
	a.settingsPage = "downloads"
	settingsView := ui.NewTester(a.settingsView, 850, 800)
	settled(settingsView)
	clickSettingRole(t, settingsView, ui.RolePopUpButton, "Download File Name")
	clickDownloadUI(t, settingsView, "Title Only")

	a.download(song("one", "Shared Title", "Artist A"))
	if a.downloadPrompt.fileName != "Shared Title" {
		t.Fatalf("dialog prefill = %q", a.downloadPrompt.fileName)
	}
	a.confirmDownloadPrompt()
	a.settings.PromptDownload = false
	a.downloadBatch([]music.Track{song("two", "Shared Title", "Artist B"), song("three", "Shared Title", "Artist C")})
	a.confirmDownloadPrompt()
	until(t, ch, func() bool { return a.downloads.active == nil })
	if len(a.downloads.tasks) != 3 {
		t.Fatalf("queued %d of 3 tracks", len(a.downloads.tasks))
	}
	for name, want := range map[string]string{"Shared Title.m4a": "/one", "Shared Title (2).m4a": "/two", "Shared Title (3).m4a": "/three"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
			t.Errorf("%s = %q, %v", name, data, err)
		}
	}
}

// 重试旧记录沿用其路径或歌手署名，新记录沿用入队时保存的名称。
func TestDownloadNamingRestoresOldAndNewRecords(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "audio") }))
	defer srv.Close()
	dir := t.TempDir()
	history := downloadHistoryPath
	downloadHistoryPath = func() string { return filepath.Join(dir, "downloads.json") }
	defer func() { downloadHistoryPath = history }()
	a := newTestApp()
	a.restoreDownloads()
	a.attachDownload(&downloadTask{track: music.Track{ID: "old-dir", Source: "fake", Name: "Old"}, artists: "Artist", dir: dir})
	a.attachDownload(&downloadTask{track: music.Track{ID: "old-path", Source: "fake", Name: "Named"}, path: filepath.Join(dir, "Fixed.mp3"), fileType: "mp3"})
	a.attachDownload(&downloadTask{track: music.Track{ID: "new", Source: "fake", Name: "New"}, artists: "Artist", dir: dir, baseName: "New - Artist"})
	for _, task := range a.downloads.tasks {
		task.card.state = backgroundTaskFailed
	}
	a.saveDownloads()

	b := newTestApp()
	b.settings.DownloadName = downloadNameTitleOnly
	b.restoreDownloads()
	ch := posts(b)
	fake(b).stream = func(_, _ string) (*music.Stream, error) { return &music.Stream{URL: srv.URL, Type: "mp3"}, nil }
	b.retryFailedDownloads()
	until(t, ch, func() bool { return b.downloads.active == nil })
	for _, name := range []string{"Artist - Old.mp3", "Fixed.mp3", "New - Artist.mp3"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != "audio" {
			t.Errorf("%s = %q, %v", name, data, err)
		}
	}
}
