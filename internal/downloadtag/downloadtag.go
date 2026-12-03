// Package downloadtag 为下载的 MP3 和 FLAC 写入标签，音频载荷按原字节复制。
package downloadtag

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	maxMetadata = 16 << 20
	maxCover    = 8 << 20
	maxText     = 64 << 10
	frontCover  = 3
)

// Fields 中的空字符串和空封面都保留对应的原标签。
type Fields struct {
	Title, Artist, Album string
	Cover                []byte
}

// Supports 判断规范化的音频类型是否支持写标签。
func Supports(format string) bool { return format == "mp3" || format == "flac" }

// Write 从 src 的文件开头读取，把结果写入独立的 dst。返回错误时，调用方应丢弃 dst，
// 因为取消或 I/O 出错时可能已写入部分内容。src 的读取位置可能改变。
func Write(ctx context.Context, dst io.Writer, src io.ReadSeeker, format string, fields Fields) error {
	if !Supports(format) {
		return fmt.Errorf("downloadtag: unsupported format %q", format)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, s := range []string{fields.Title, fields.Artist, fields.Album} {
		if len(s) > maxText || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return errors.New("downloadtag: invalid or oversized text field")
		}
	}
	p, err := readCover(fields.Cover)
	if err != nil {
		return err
	}
	size, err := src.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	w := contextWriter{ctx, dst}
	var header []byte
	var offset int64
	if format == "mp3" {
		header, offset, err = mp3Header(ctx, src, size, fields, p)
	} else {
		header, offset, err = flacHeader(ctx, src, size, fields, p)
	}
	if err != nil {
		return fmt.Errorf("downloadtag: %s: %w", format, err)
	}
	if _, err := src.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	// 让标签与音频都经过定长的写入，取消后无需等整张封面写完。
	for len(header) != 0 {
		n := min(len(header), 64<<10)
		if _, err := w.Write(header[:n]); err != nil {
			return err
		}
		header = header[n:]
	}
	written, err := io.Copy(w, io.LimitReader(contextReader{ctx, src}, size-offset))
	if err != nil {
		return err
	}
	if written != size-offset {
		return io.ErrUnexpectedEOF
	}
	return ctx.Err()
}

type contextReader struct {
	ctx context.Context
	src io.Reader
}

func (r contextReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(b)
}

type contextWriter struct {
	ctx context.Context
	dst io.Writer
}

func (w contextWriter) Write(b []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := w.dst.Write(b)
	if err == nil && n != len(b) {
		err = io.ErrShortWrite
	}
	return n, err
}

func readAt(src io.ReadSeeker, b []byte, offset int64) error {
	if _, err := src.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	_, err := io.ReadFull(src, b)
	return err
}

type cover struct {
	mime                 string
	width, height, depth uint32
	colors               uint32
	data                 []byte
}

func readCover(b []byte) (cover, error) {
	if len(b) == 0 {
		return cover{}, nil
	}
	if len(b) > maxCover {
		return cover{}, errors.New("downloadtag: cover exceeds size limit")
	}
	// 先限制像素，再验证完整图像，避免写入能读头但无法显示的封面。
	var cfg image.Config
	var mime string
	var err error
	r := bytes.NewReader(b)
	switch {
	case len(b) >= 33 && bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")):
		cfg, err = png.DecodeConfig(r)
		mime = "image/png"
	case bytes.HasPrefix(b, []byte{0xff, 0xd8}):
		cfg, err = jpeg.DecodeConfig(r)
		mime = "image/jpeg"
	default:
		return cover{}, errors.New("downloadtag: expected a JPEG or PNG cover")
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 4096 || cfg.Height > 4096 {
		return cover{}, errors.New("downloadtag: invalid or oversized JPEG or PNG cover")
	}
	if _, _, err := image.Decode(bytes.NewReader(b)); err != nil {
		return cover{}, errors.New("downloadtag: invalid JPEG or PNG cover data")
	}
	p := cover{mime: mime, width: uint32(cfg.Width), height: uint32(cfg.Height), data: b}
	if mime == "image/png" {
		// IHDR 的位深是单通道位数，FLAC PICTURE 记录每像素的总位数。
		channels := [...]uint32{1, 0, 3, 1, 2, 0, 4}
		p.depth = uint32(b[24]) * channels[b[25]]
		if palette, ok := cfg.ColorModel.(color.Palette); ok {
			p.colors = uint32(len(palette))
		}
	} else {
		switch cfg.ColorModel {
		case color.GrayModel:
			p.depth = 8
		case color.CMYKModel:
			p.depth = 32
		default:
			p.depth = 24
		}
	}
	return p, nil
}
