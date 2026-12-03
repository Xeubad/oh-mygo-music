package downloadtag

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"strings"

	flacframe "github.com/mewkiz/flac/frame"
)

const (
	flacComment = 4
	flacPicture = 6
	flacLast    = 0x80
)

func flacHeader(ctx context.Context, src io.ReadSeeker, size int64, fields Fields, p cover) ([]byte, int64, error) {
	var h [4]byte
	if err := readAt(src, h[:], 0); err != nil {
		return nil, 0, err
	}
	if string(h[:]) != "fLaC" {
		return nil, 0, errors.New("missing native FLAC marker")
	}
	out := []byte("fLaC")
	var lastBlock int
	add := func(kind byte, data []byte) error {
		n := len(data)
		if n > 0xffffff || len(out)+4+n > maxMetadata {
			return errors.New("FLAC metadata exceeds size limit")
		}
		lastBlock = len(out)
		out = append(out, kind, byte(n>>16), byte(n>>8), byte(n))
		out = append(out, data...)
		return nil
	}
	const maxBlocks = 4096
	offset := int64(4)
	foundComment := false
	updates := []vorbisField{{"TITLE", fields.Title}, {"ARTIST", fields.Artist}, {"ALBUM", fields.Album}}
	for i := 0; ; i++ {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		if i == maxBlocks || size-offset < 4 {
			return nil, 0, errors.New("invalid FLAC metadata block count")
		}
		if _, err := io.ReadFull(src, h[:]); err != nil {
			return nil, 0, err
		}
		kind, last := h[0]&0x7f, h[0]&flacLast != 0
		n := int(h[1])<<16 | int(h[2])<<8 | int(h[3])
		offset += 4 + int64(n)
		if offset > maxMetadata || offset > size || kind == 127 || (i == 0) != (kind == 0) || kind == 0 && n != 34 {
			return nil, 0, errors.New("invalid FLAC metadata block")
		}
		data := make([]byte, n)
		if _, err := io.ReadFull(src, data); err != nil {
			return nil, 0, err
		}
		skip := false
		switch kind {
		case 0:
			minSize, maxSize := binary.BigEndian.Uint16(data), binary.BigEndian.Uint16(data[2:])
			sampleRate := binary.BigEndian.Uint32(data[10:]) >> 12
			if minSize < 16 || maxSize < minSize || sampleRate == 0 {
				return nil, 0, errors.New("invalid FLAC STREAMINFO")
			}
		case flacComment:
			if foundComment {
				return nil, 0, errors.New("multiple FLAC Vorbis comment blocks")
			}
			foundComment = true
			var err error
			data, err = updateVorbis(data, updates, len(p.data) > 0)
			if err != nil {
				return nil, 0, err
			}
		case flacPicture:
			typ, err := flacPictureType(data)
			if err != nil {
				return nil, 0, err
			}
			skip = typ == frontCover && len(p.data) > 0
		}
		if !skip {
			if err := add(kind, data); err != nil {
				return nil, 0, err
			}
		}
		if last {
			break
		}
	}
	// shortcut: 仅校验首帧头及其校验和，有完整音频校验需求时再逐帧检查。
	if size-offset < 10 {
		return nil, 0, errors.New("missing or truncated FLAC frame")
	}
	if _, err := flacframe.New(io.LimitReader(src, 16)); err != nil {
		return nil, 0, err
	}
	if !foundComment && (fields.Title != "" || fields.Artist != "" || fields.Album != "") {
		data := appendSized(nil, []byte("Oh MyGo Music"), binary.LittleEndian)
		data = binary.LittleEndian.AppendUint32(data, 0)
		data, err := updateVorbis(data, updates, false)
		if err != nil {
			return nil, 0, err
		}
		if err := add(flacComment, data); err != nil {
			return nil, 0, err
		}
	}
	if len(p.data) > 0 {
		// 旧的非正面图仍保留，正面图放在最后供只返回最后一张图的读取器选择。
		if err := add(flacPicture, flacCover(p)); err != nil {
			return nil, 0, err
		}
	}
	out[lastBlock] |= flacLast
	return out, offset, nil
}

type vorbisField struct{ key, value string }

func updateVorbis(data []byte, updates []vorbisField, replaceCover bool) ([]byte, error) {
	_, comments, ok := takeSized(data, binary.LittleEndian)
	if !ok || len(comments) < 4 {
		return nil, errors.New("invalid Vorbis comment header")
	}
	n := binary.LittleEndian.Uint32(comments)
	if uint64(n)*6 > uint64(len(comments)-4) { // 每项至少有长度、一个键字符和等号。
		return nil, errors.New("invalid Vorbis comment count")
	}
	prefix := len(data) - len(comments)
	out := append([]byte(nil), data[:prefix+4]...)
	comments = comments[4:]
	var kept uint32
	for range n {
		entry, rest, ok := takeSized(comments, binary.LittleEndian)
		key, value, hasKey := bytes.Cut(entry, []byte{'='})
		if !ok || !hasKey || len(key) == 0 {
			return nil, errors.New("invalid Vorbis comment entry")
		}
		replace := false
		for _, f := range updates {
			if f.value != "" && strings.EqualFold(string(key), f.key) {
				replace = true
				break
			}
		}
		if replaceCover && strings.EqualFold(string(key), "METADATA_BLOCK_PICTURE") {
			// 部分编码器用注释存图片，替换前也需分辨正面图和其他图。
			decoded := make([]byte, base64.StdEncoding.DecodedLen(len(value)))
			count, err := base64.StdEncoding.Decode(decoded, value)
			if err != nil {
				return nil, err
			}
			typ, err := flacPictureType(decoded[:count])
			if err != nil {
				return nil, err
			}
			replace = typ == frontCover
		}
		if !replace {
			out = append(out, comments[:4+len(entry)]...)
			kept++
		}
		comments = rest
	}
	if len(comments) != 0 {
		return nil, errors.New("unexpected bytes after Vorbis comments")
	}
	for _, f := range updates {
		if f.value != "" {
			out = appendSized(out, []byte(f.key+"="+f.value), binary.LittleEndian)
			kept++
		}
	}
	binary.LittleEndian.PutUint32(out[prefix:], kept)
	return out, nil
}

func takeSized(data []byte, order binary.ByteOrder) (field, rest []byte, ok bool) {
	if len(data) < 4 {
		return nil, nil, false
	}
	n := order.Uint32(data)
	if uint64(n) > uint64(len(data)-4) {
		return nil, nil, false
	}
	return data[4 : 4+int(n)], data[4+int(n):], true
}

func appendSized(data, field []byte, order binary.ByteOrder) []byte {
	var n [4]byte
	order.PutUint32(n[:], uint32(len(field)))
	data = append(data, n[:]...)
	return append(data, field...)
}

func flacPictureType(data []byte) (uint32, error) {
	if len(data) >= 4 {
		typ := binary.BigEndian.Uint32(data)
		_, rest, ok := takeSized(data[4:], binary.BigEndian) // MIME
		if ok {
			_, rest, ok = takeSized(rest, binary.BigEndian) // 描述
			if ok && len(rest) >= 20 {
				_, trailing, ok := takeSized(rest[16:], binary.BigEndian)
				if ok && len(trailing) == 0 && typ <= 20 {
					return typ, nil
				}
			}
		}
	}
	return 0, errors.New("invalid FLAC PICTURE block")
}

func flacCover(p cover) []byte {
	out := binary.BigEndian.AppendUint32(nil, frontCover)
	out = appendSized(out, []byte(p.mime), binary.BigEndian)
	for _, n := range []uint32{0, p.width, p.height, p.depth, p.colors} { // 首个 0 是空描述的长度。
		out = binary.BigEndian.AppendUint32(out, n)
	}
	return appendSized(out, p.data, binary.BigEndian)
}
