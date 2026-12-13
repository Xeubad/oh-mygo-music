package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"mygo-music/internal/downloadtag"
	"mygo-music/internal/local"
	"mygo-music/internal/music"
)

const (
	downloadResourceTimeout = 5 * time.Second
	downloadCoverLimit      = 8 << 20
	downloadLyricsLimit     = 1 << 20
)

func downloadLRCPath(path string) string {
	if path == "" {
		return ""
	}
	return strings.TrimSuffix(path, filepath.Ext(path)) + ".lrc"
}

func loadDownloadLyrics(ctx context.Context, src music.Source, id string) string {
	return sourceLRC(sourceLyrics(ctx, src, id))
}

func sourceLyrics(ctx context.Context, src music.Source, id string) *music.Lyrics {
	ctx, cancel := context.WithTimeout(ctx, downloadResourceTimeout)
	defer cancel()
	var words *music.Lyrics
	var err error
	// 插件调用必须可中止，避免取消下载后留下无界等待的歌词请求。
	switch src := src.(type) {
	case interface {
		LyricsContext(context.Context, string) (*music.Lyrics, error)
	}:
		words, err = src.LyricsContext(ctx, id)
	case *local.Source:
		words, err = src.Lyrics(id)
	}
	if err != nil || ctx.Err() != nil {
		return nil
	}
	return words
}

func sourceLRC(words *music.Lyrics) string {
	if words == nil {
		return ""
	}
	// 源 LRC 原样保留（包括源自带的 offset），本机播放偏移不参与导出。
	if len(words.LRC) <= downloadLyricsLimit && utf8.ValidString(words.LRC) && strings.TrimSpace(words.LRC) != "" {
		return words.LRC
	}
	if len(words.Lines) > downloadLyricsLimit/12 {
		return ""
	}
	lines := append([]music.LyricLine(nil), words.Lines...)
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].Start < lines[j].Start })
	var out strings.Builder
	for _, line := range lines {
		if line.Start < 0 {
			continue
		}
		text := strings.TrimSpace(line.Text)
		if text == "" {
			var joined strings.Builder
			for _, w := range line.Words {
				if len(w.Text) > downloadLyricsLimit-joined.Len() {
					return ""
				}
				joined.WriteString(w.Text)
			}
			text = strings.TrimSpace(joined.String())
		}
		if text == "" || !utf8.ValidString(text) {
			continue
		}
		if len(text) > downloadLyricsLimit-out.Len() {
			return ""
		}
		text = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(text)
		fmt.Fprintf(&out, "[%02d:%02d.%03d]%s\n", line.Start/60000, line.Start/1000%60, line.Start%1000, text)
		if out.Len() > downloadLyricsLimit {
			return ""
		}
	}
	return out.String()
}

func loadDownloadCover(ctx context.Context, u string, localSource bool) []byte {
	if u == "" || ctx.Err() != nil {
		return nil
	}
	if path, localFile := music.PathOf(u); localFile {
		// 只有本地曲库能提供文件路径，在线插件不能借封面读取任意文件。
		if !localSource {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > downloadCoverLimit {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, downloadCoverLimit+1))
		if err == nil && len(data) <= downloadCoverLimit {
			return data
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, downloadResourceTimeout)
	defer cancel()
	if data, err := music.FetchImageContext(ctx, music.SizedImage(u, 600), downloadCoverLimit); err == nil {
		return data
	}
	return nil
}

// 暂存路径都源于本次登记的唯一名称。创建失败时不清理不属于本次尝试的文件。
func stageDownloadExtra(path string, write func(*os.File) error) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err = errors.Join(write(f), f.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func stageDownloadTags(ctx context.Context, taggedPath, audioPath, format string, fields downloadtag.Fields) bool {
	write := func(f *os.File) error {
		src, err := os.Open(audioPath)
		if err != nil {
			return err
		}
		defer src.Close()
		return downloadtag.Write(ctx, f, src, format, fields)
	}
	if stageDownloadExtra(taggedPath, write) == nil {
		return true
	}
	// 可选封面不兼容时，仍尝试写文字，保留已有的内嵌封面。
	if len(fields.Cover) > 0 && ctx.Err() == nil {
		fields.Cover = nil
		return stageDownloadExtra(taggedPath, write) == nil
	}
	return false
}
