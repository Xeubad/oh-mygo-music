package downloadtag

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"unicode/utf16"
)

func mp3Header(ctx context.Context, src io.ReadSeeker, size int64, fields Fields, p cover) ([]byte, int64, error) {
	if size < 10 {
		return nil, 0, errors.New("missing MP3 audio")
	}
	var h [10]byte
	if err := readAt(src, h[:], 0); err != nil {
		return nil, 0, err
	}
	version, offset := byte(3), int64(0)
	var body []byte
	if string(h[:3]) == "ID3" {
		version = h[3]
		n := syncSafe(h[6:])
		// 保留原版本，避免把 v2.4 特有的帧和编码误写为 v2.3。
		if (version != 3 && version != 4) || h[4] != 0 || h[5] != 0 || n < 0 || n > maxMetadata || int64(n)+10 > size {
			return nil, 0, errors.New("unsupported or malformed ID3v2 header")
		}
		offset = int64(n) + 10
		body = make([]byte, n)
		if _, err := io.ReadFull(src, body); err != nil {
			return nil, 0, err
		}
	}
	if err := checkMP3Audio(src, offset, size); err != nil {
		return nil, 0, err
	}

	out := []byte{'I', 'D', '3', version, 0, 0, 0, 0, 0, 0}
	fieldsByID := map[string]string{"TIT2": fields.Title, "TPE1": fields.Artist, "TALB": fields.Album}
	if len(p.data) > 0 {
		// 有的读取器只认首张图，正面封面放在非正面图片之前。
		prefix := []byte("\x00" + p.mime + "\x00\x03\x00")
		out = appendID3Frame(out, version, "APIC", prefix, p.data)
	}
	for len(body) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		if body[0] == 0 && len(bytes.Trim(body, "\x00")) == 0 {
			break // 标签内部填充可以省去，文件中的音频偏移仍按原标签尺寸计算。
		}
		if len(body) < 10 || !validID3ID(body[:4]) {
			return nil, 0, errors.New("invalid ID3v2 frame header")
		}
		n := int64(binary.BigEndian.Uint32(body[4:8]))
		if version == 4 {
			n = int64(syncSafe(body[4:8]))
		}
		if n <= 0 || n > int64(len(body)-10) {
			return nil, 0, errors.New("invalid ID3v2 frame size")
		}
		id, data := string(body[:4]), body[10:10+n]
		replace := fieldsByID[id] != ""
		if id == "APIC" && len(p.data) > 0 {
			// 压缩等格式标志改变图像帧布局，无法可靠判断它是不是正面封面。
			if body[9] != 0 {
				return nil, 0, errors.New("unsupported ID3v2 picture frame flags")
			}
			typ, err := id3PictureType(data)
			if err != nil {
				return nil, 0, err
			}
			replace = typ == frontCover
		}
		if !replace {
			if len(out)+10+int(n) > maxMetadata {
				return nil, 0, errors.New("ID3v2 metadata exceeds size limit")
			}
			out = append(out, body[:10+n]...)
		}
		body = body[10+n:]
	}
	for _, id := range []string{"TIT2", "TPE1", "TALB"} {
		text := fieldsByID[id]
		if text == "" {
			continue
		}
		if version == 4 { // ID3v2.4 支持直接存 UTF-8。
			out = appendID3Frame(out, version, id, []byte{3}, []byte(text))
			continue
		}
		data := []byte{1, 0xff, 0xfe} // v2.3 使用带 BOM 的 UTF-16。
		for _, u := range utf16.Encode([]rune(text)) {
			data = binary.LittleEndian.AppendUint16(data, u)
		}
		out = appendID3Frame(out, version, id, data)
	}
	if len(out) > maxMetadata {
		return nil, 0, errors.New("ID3v2 metadata exceeds size limit")
	}
	if len(out) == 10 {
		return nil, offset, nil
	}
	putSyncSafe(out[6:10], len(out)-10)
	return out, offset, nil
}

func id3PictureType(b []byte) (byte, error) {
	if len(b) < 4 || b[0] > 3 {
		return 0, errors.New("invalid ID3v2 picture frame")
	}
	_, data, ok := bytes.Cut(b[1:], []byte{0}) // MIME 类型以单个 NUL 结尾。
	if !ok || len(data) < 3 || data[0] > 20 {
		return 0, errors.New("invalid ID3v2 picture frame")
	}
	return data[0], nil
}

func appendID3Frame(dst []byte, version byte, id string, parts ...[]byte) []byte {
	n := 0
	for _, b := range parts {
		n += len(b)
	}
	dst = append(dst, id...)
	dst = binary.BigEndian.AppendUint32(dst, uint32(n))
	if version == 4 {
		putSyncSafe(dst[len(dst)-4:], n)
	}
	dst = append(dst, 0, 0)
	for _, b := range parts {
		dst = append(dst, b...)
	}
	return dst
}

func validID3ID(b []byte) bool {
	for _, c := range b {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func syncSafe(b []byte) int {
	if (b[0]|b[1]|b[2]|b[3])&0x80 != 0 {
		return -1
	}
	return int(b[0])<<21 | int(b[1])<<14 | int(b[2])<<7 | int(b[3])
}

func putSyncSafe(b []byte, n int) {
	b[0], b[1], b[2], b[3] = byte(n>>21), byte(n>>14)&0x7f, byte(n>>7)&0x7f, byte(n)&0x7f
}

func checkMP3Audio(src io.ReadSeeker, start, end int64) error {
	var h [4]byte
	if end-start >= 128 {
		if err := readAt(src, h[:3], end-128); err != nil {
			return err
		}
		if string(h[:3]) == "TAG" {
			end -= 128 // ID3v1 仍按原字节复制，仅在识别首帧时从总长度扣除。
		}
	}
	// shortcut: 只确认起始的一到两帧，若需报告音频坏帧则另做完整检查。
	for range 2 {
		if end-start < 4 {
			return errors.New("missing MPEG Layer III frame")
		}
		if err := readAt(src, h[:], start); err != nil {
			return err
		}
		n := mp3FrameSize(h)
		if n == 0 || int64(n) > end-start {
			return errors.New("invalid or truncated MPEG Layer III frame")
		}
		start += int64(n)
		if start == end {
			break
		}
	}
	return nil
}

func mp3FrameSize(h [4]byte) int {
	version, bitrate, rate := h[1]>>3&3, h[2]>>4, h[2]>>2&3
	if h[0] != 0xff || h[1]&0xe6 != 0xe2 || version == 1 || bitrate == 0 || bitrate == 15 || rate == 3 || h[3]&3 == 2 {
		return 0
	}
	// Layer III 的帧长随 MPEG 版本变化，不能只靠同步字判断是假文件还是完整帧。
	mpeg1 := [...]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320}
	mpeg2 := [...]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160}
	hz := [...]int{44100, 48000, 32000}[rate]
	pad := int(h[2] >> 1 & 1)
	if version == 3 {
		return 144000*mpeg1[bitrate]/hz + pad
	}
	if version == 0 {
		hz /= 4
	} else {
		hz /= 2
	}
	return 72000*mpeg2[bitrate]/hz + pad
}
