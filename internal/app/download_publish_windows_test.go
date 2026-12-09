package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// 另一格式在歌词链接成功后出现时，播放器不能锁住尚未确认的歌词，新下载应编号避让。
func TestReviewLateCrossFormatWithLockedLRC(t *testing.T) {
	dir := t.TempDir()
	audio, lyrics := filepath.Join(dir, "audio.part"), filepath.Join(dir, "lyrics.part")
	path, other := filepath.Join(dir, "X.flac"), filepath.Join(dir, "X.mp3")
	lrcPath := downloadLRCPath(path)
	const newLyrics = "[00:01.000]FLAC lyrics"
	for file, contents := range map[string]string{audio: "FLAC", lyrics: newLyrics} {
		if err := os.WriteFile(file, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := linkDownloadLyrics
	t.Cleanup(func() { linkDownloadLyrics = link })
	var attemptedOpen bool
	var openErr error
	linkDownloadLyrics = func(src, dst string) error {
		if err := link(src, dst); err != nil || dst != lrcPath {
			return err
		}
		if err := os.WriteFile(other, []byte("independent MP3"), 0o600); err != nil {
			t.Fatal(err)
		}
		name, err := syscall.UTF16PtrFromString(dst)
		if err != nil {
			t.Fatal(err)
		}
		attemptedOpen = true
		// 模拟播放器的读锁。若拿到锁，则一直保留到发布完成后再释放。
		handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		openErr = err
		if err == nil {
			t.Cleanup(func() { _ = syscall.CloseHandle(handle) })
		}
		return nil
	}
	got, err := publishNumberedDownload(context.Background(), path, false, func(candidate string) error {
		return publishDownloadFiles(candidate, audio, "", lyrics)
	})
	if !attemptedOpen {
		t.Fatal("did not attempt to lock the newly linked lyrics")
	}
	if b, err := os.ReadFile(other); err != nil || string(b) != "independent MP3" {
		t.Fatalf("independent audio changed: %q, %v", b, err)
	}
	for _, file := range []string{path, lrcPath} {
		if _, statErr := os.Lstat(file); !os.IsNotExist(statErr) {
			t.Fatalf("candidate left behind: %s, stat=%v, publish=%v", file, statErr, err)
		}
	}
	if !errors.Is(openErr, windows.ERROR_SHARING_VIOLATION) {
		t.Fatalf("expected the open to fail with a sharing violation, got %v", openErr)
	}
	if want := filepath.Join(dir, "X (2).flac"); err != nil || got != want {
		t.Fatalf("numbered publication: got %q, error=%v, want %q", got, err, want)
	}
	for file, want := range map[string]string{got: "FLAC", downloadLRCPath(got): newLyrics} {
		if b, err := os.ReadFile(file); err != nil || string(b) != want {
			t.Fatalf("numbered download %s: got %q, %v, want %q", file, b, err, want)
		}
	}
}

// 恢复中断任务时，歌词暂存创建失败后留下的外部文件必须保留。
func TestReviewInterruptedDoesNotDeleteForeignLyricsStage(t *testing.T) {
	dir := t.TempDir()
	const partName = ".mygo-download-123-1-456-extra.part"
	foreign := filepath.Join(dir, partName+".lrc.part")
	if err := os.WriteFile(foreign, []byte("external marker"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := stageDownloadExtra(foreign, func(*os.File) error {
		t.Fatal("stage unexpectedly took ownership")
		return nil
	}); !os.IsExist(err) {
		t.Fatalf("staging collision was not exercised: %v", err)
	}
	history := downloadHistoryPath
	downloadHistoryPath = func() string { return filepath.Join(dir, "downloads.json") }
	t.Cleanup(func() { downloadHistoryPath = history })
	a := newTestApp()
	a.restoreDownloads()
	track := song("probe", "Probe")
	track.Source = "fake"
	a.attachDownload(&downloadTask{track: track, dir: dir, tempPart: partName})
	a.downloads.tasks[0].card.state = backgroundTaskRunning
	a.saveDownloads()
	b := newTestApp()
	b.restoreDownloads()
	if len(b.downloads.tasks) != 1 || b.downloads.tasks[0].card.state != backgroundTaskFailed {
		t.Fatal("did not take interrupted recovery branch")
	}
	if got, err := os.ReadFile(foreign); err != nil || string(got) != "external marker" {
		t.Fatalf("interruption recovery changed external file: %q, %v", got, err)
	}
}
