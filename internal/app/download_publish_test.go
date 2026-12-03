package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mygo-music/internal/music"
)

// 可选歌词暂存失败时，仍保存可安全发布的音频，提示歌词未保存并保留旧文件。
func TestReviewOptionalLyricsStageFailureKeepsAudio(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "synthetic audio")
	}))
	defer srv.Close()
	for _, tc := range []struct {
		name, stem string
		oldLyrics  bool
	}{
		{name: "free target", stem: "Track"},
		{name: "occupied lyrics", stem: "Track (2)", oldLyrics: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			const oldLyrics = "[00:00.000]existing"
			if tc.oldLyrics {
				if err := os.WriteFile(filepath.Join(dir, "Track.lrc"), []byte(oldLyrics), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			a := newTestApp()
			historyPath := downloadHistoryPath
			downloadHistoryPath = func() string { return filepath.Join(dir, "history.json") }
			defer func() { downloadHistoryPath = historyPath }()
			a.restoreDownloads()
			a.settings.DownloadDirectory, a.settings.PromptDownload, a.settings.DownloadLyrics = dir, true, true
			ch := posts(a)
			fake(a).stream = func(_, _ string) (*music.Stream, error) {
				return &music.Stream{URL: srv.URL, Type: "m4a"}, nil
			}
			fake(a).lyricsCtx = func(_ context.Context, _ string) (*music.Lyrics, error) {
				// 音频已暂存，在应用创建歌词暂存文件前由外部占住该路径。
				parts, err := filepath.Glob(filepath.Join(dir, ".mygo-download-*.part"))
				if err != nil || len(parts) != 1 {
					return nil, os.ErrNotExist
				}
				if err := os.Mkdir(parts[0]+".lrc.part", 0o700); err != nil {
					return nil, err
				}
				return &music.Lyrics{LRC: "[00:00.000]optional"}, nil
			}
			a.download(song("probe", "Synthetic song"))
			a.downloadPrompt.fileName = "Track"
			a.confirmDownloadPrompt()
			until(t, ch, func() bool { return a.downloads.active == nil })
			d := a.downloads.tasks[0]
			if d.card.state != backgroundTaskSucceeded || d.card.status != T("Audio saved, lyrics not saved") {
				t.Fatalf("download status = %q (state %v), want success with lyrics warning", d.card.status, d.card.state)
			}
			restored := newTestApp()
			restored.restoreDownloads()
			if len(restored.downloads.tasks) != 1 || restored.downloads.tasks[0].card.status != d.card.status {
				t.Fatal("download history did not retain the lyrics warning")
			}
			if got := filepath.Base(d.path); got != tc.stem+".m4a" {
				t.Fatalf("saved path = %q, want %s.m4a", got, tc.stem)
			}
			if got := readDownloadOutput(t, dir, tc.stem+".m4a"); string(got) != "synthetic audio" {
				t.Fatalf("wrong audio: %q", got)
			}
			if _, err := os.Lstat(filepath.Join(dir, tc.stem+".lrc")); !os.IsNotExist(err) {
				t.Fatalf("unexpected LRC at saved stem: %v", err)
			}
			if tc.oldLyrics {
				if got := readDownloadOutput(t, dir, "Track.lrc"); string(got) != oldLyrics {
					t.Fatalf("old lyrics changed: %q", got)
				}
				if _, err := os.Lstat(filepath.Join(dir, "Track.m4a")); !os.IsNotExist(err) {
					t.Fatalf("audio was published next to old lyrics: %v", err)
				}
			}
			blocked, err := filepath.Glob(filepath.Join(dir, ".mygo-download-*.lrc.part"))
			if err != nil || len(blocked) != 1 {
				t.Fatalf("external staging collision was not preserved: %v, %v", blocked, err)
			}
		})
	}
}

// 另一格式在同名检查后落盘时，新音频和歌词一起避让，已创建的文件保持原样。
func TestReviewLateCrossFormatDoesNotAttachLyricsToExistingAudio(t *testing.T) {
	for _, withOldLyrics := range []bool{false, true} {
		name := "audio only"
		if withOldLyrics {
			name = "audio and lyrics"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			original := filepath.Join(dir, "X.mp3")
			path := filepath.Join(dir, "X.flac")
			part, lyrics := filepath.Join(dir, "audio.part"), filepath.Join(dir, "lyrics.part")
			const oldAudio, oldLyrics = "original MP3 audio", "[00:01.000]for MP3"
			const newAudio, newLyrics = "new FLAC audio", "[00:01.000]for FLAC"
			for name, content := range map[string]string{part: newAudio, lyrics: newLyrics} {
				if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := publishNumberedDownload(context.Background(), path, false, func(candidate string) error {
				if candidate == path {
					if err := os.WriteFile(original, []byte(oldAudio), 0o600); err != nil {
						return err
					}
					if withOldLyrics {
						if err := os.WriteFile(downloadLRCPath(path), []byte(oldLyrics), 0o600); err != nil {
							return err
						}
					}
				}
				return publishDownloadFiles(candidate, part, "", lyrics)
			})
			if err != nil || filepath.Base(got) != "X (2).flac" {
				t.Fatalf("published %q, %v, want X (2).flac", got, err)
			}
			wantFiles := map[string]string{"X.mp3": oldAudio, "X (2).flac": newAudio, "X (2).lrc": newLyrics}
			if withOldLyrics {
				wantFiles["X.lrc"] = oldLyrics
			} else if _, err := os.Lstat(downloadLRCPath(path)); !os.IsNotExist(err) {
				t.Fatalf("existing MP3 picked up the new LRC: %v", err)
			}
			for name, want := range wantFiles {
				if got := readDownloadOutput(t, dir, name); string(got) != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatalf("first candidate left behind FLAC audio: %v", err)
			}
		})
	}
}
