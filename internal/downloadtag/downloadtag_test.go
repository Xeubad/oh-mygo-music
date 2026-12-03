package downloadtag

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"testing"

	"github.com/dhowden/tag"
	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

// 新建 ID3v2 后，独立读取器能读回 Unicode 标签和 JPEG，原音频及尾标签保持原字节。
func TestMP3Write(t *testing.T) {
	src := append(silentMP3(2), append([]byte("TAG"), make([]byte, 125)...)...)
	want := Fields{"春の歌🌸", "乐队", "專輯", testImage(t, "jpeg")}
	out := writeForTest(t, "mp3", src, want)
	got := readTags(t, out)
	assertFields(t, got, want, "image/jpeg")
	if !bytes.Equal(mp3Payload(t, out), src) {
		t.Fatal("MP3 audio or ID3v1 trailer changed")
	}
}

// 更新 ID3v2.4 时，同名旧标题和旧正面图被替换，专辑、歌词和背面图保留。
func TestMP3Preserve(t *testing.T) {
	oldCover := testImage(t, "jpeg")
	back := testImage(t, "png")
	art := func(kind byte, mime string, data []byte) []byte {
		return append(append([]byte("\x00"+mime+"\x00"), kind, 0), data...)
	}
	audio := silentMP3(1)
	src := append(testID3(4,
		testFrame(4, "TIT2", []byte("\x03旧标题")),
		testFrame(4, "TALB", []byte("\x03旧专辑")),
		testFrame(4, "USLT", []byte("\x03eng\x00原歌词")),
		testFrame(4, "APIC", art(3, "image/jpeg", oldCover)),
		testFrame(4, "APIC", art(4, "image/png", back)),
	), audio...)
	withoutCover := writeForTest(t, "mp3", src, Fields{Title: "无新封面"})
	if p := readTags(t, withoutCover).Picture(); p == nil || !bytes.Equal(p.Data, oldCover) {
		t.Fatal("omitting a cover must preserve the front picture")
	}
	want := Fields{"新标题", "新歌手", "旧专辑", testImage(t, "png")}
	out := writeForTest(t, "mp3", src, Fields{Title: want.Title, Artist: want.Artist, Cover: want.Cover})
	got := readTags(t, out)
	assertFields(t, got, want, "image/png")
	if got.Lyrics() != "原歌词" {
		t.Errorf("lyrics changed: %q", got.Lyrics())
	}
	var fronts, backs int
	for _, v := range got.Raw() {
		if p, ok := v.(*tag.Picture); ok {
			switch p.Type {
			case "Cover (front)":
				fronts++
			case "Cover (back)":
				backs++
				if !bytes.Equal(p.Data, back) {
					t.Error("existing back picture changed")
				}
			}
		}
	}
	if fronts != 1 || backs != 1 {
		t.Errorf("expected two pictures, got %d front and %d back", fronts, backs)
	}
	if !bytes.Equal(mp3Payload(t, out), audio) {
		t.Fatal("MP3 audio changed")
	}
}

// FLAC 的大小写混合旧标题能被替换，其他注释、背面图和音频帧保持原样。
func TestFLACWrite(t *testing.T) {
	oldCover, back := testImage(t, "jpeg"), testImage(t, "png")
	comment := &meta.VorbisComment{Vendor: "test vendor", Tags: [][2]string{{"TiTlE", "旧标题"}, {"TITLE", "重复旧标题"}, {"LYRICS", "原歌词"}, {"TRACKNUMBER", "7"}}}
	src := silentFLAC(t,
		&meta.Block{Header: meta.Header{Type: meta.TypeVorbisComment, Length: 1}, Body: comment},
		testPictureBlock(4, "image/png", back), testPictureBlock(3, "image/jpeg", oldCover),
	)
	withoutCover := writeForTest(t, "flac", src, Fields{Title: "无新封面"})
	if p := readTags(t, withoutCover).Picture(); p == nil || !bytes.Equal(p.Data, oldCover) {
		t.Fatal("omitting a cover must preserve the front picture")
	}
	want := Fields{"新标题🎶", "乐队", "專輯", testImage(t, "png")}
	out := writeForTest(t, "flac", src, want)
	got := readTags(t, out)
	assertFields(t, got, want, "image/png")
	if track, _ := got.Track(); got.Lyrics() != "原歌词" || track != 7 || got.Raw()["vendor"] != "test vendor" {
		t.Errorf("unrelated Vorbis tags changed: %v", got.Raw())
	}
	audio, _ := flacPayload(t, src)
	writtenAudio, writtenBlocks := flacPayload(t, out)
	if !bytes.Equal(audio, writtenAudio) {
		t.Fatal("FLAC audio changed")
	}
	var fronts, backs int
	for _, block := range writtenBlocks {
		if p, ok := block.Body.(*meta.Picture); ok {
			switch p.Type {
			case 3:
				fronts++
				if p.Width != 3 || p.Height != 2 || !bytes.Equal(p.Data, want.Cover) {
					t.Error("new front picture or its dimensions are incorrect")
				}
			case 4:
				backs++
				if !bytes.Equal(p.Data, back) {
					t.Error("existing back picture changed")
				}
			}
		}
	}
	if fronts != 1 || backs != 1 {
		t.Errorf("expected two pictures, got %d front and %d back", fronts, backs)
	}
}

// 裸 FLAC 能新建 Vorbis comment 与 PICTURE 块。
func TestFLACWithoutTags(t *testing.T) {
	src := silentFLAC(t)
	want := Fields{"灯", "乐队", "专辑", testImage(t, "jpeg")}
	out := writeForTest(t, "flac", src, want)
	assertFields(t, readTags(t, out), want, "image/jpeg")
}

// 无法确认容器结构或封面类型时，写入应失败且不产生输出。
func TestWriteRejectsInvalidInput(t *testing.T) {
	badFrame := testFrame(3, "TIT2", []byte("\x00name"))
	badFrame[7]++
	brokenMP3 := append(testID3(3, badFrame), silentMP3(1)...)
	brokenFLAC := bytes.Clone(silentFLAC(t))
	brokenFLAC[42] = 0
	for _, tc := range []struct {
		name, format string
		src, cover   []byte
	}{
		{"unsupported", "m4a", silentMP3(1), nil},
		{"wrong format", "mp3", silentFLAC(t), nil},
		{"short MP3", "mp3", silentMP3(1)[:30], nil},
		{"truncated ID3 frame", "mp3", brokenMP3, nil},
		{"metadata without FLAC frame", "flac", brokenFLAC[:42], nil},
		{"broken FLAC frame", "flac", brokenFLAC, nil},
		{"invalid picture", "mp3", silentMP3(1), []byte("\x89PNG\r\n\x1a\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := Write(context.Background(), &out, bytes.NewReader(tc.src), tc.format, Fields{Title: "x", Cover: tc.cover}); err == nil || out.Len() != 0 {
				t.Fatalf("error=%v, output=%d bytes", err, out.Len())
			}
		})
	}
}

// 复制音频时取消任务，应提前结束并让调用方收到取消错误。
func TestWriteCancelsDuringCopy(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	src := silentMP3(400)
	written, calls := 0, 0
	dst := writerFunc(func(b []byte) (int, error) {
		written += len(b)
		calls++
		if calls == 2 { // 首次写标签，第二次开始复制音频。
			cancel()
		}
		return len(b), nil
	})
	err := Write(ctx, dst, bytes.NewReader(src), "mp3", Fields{Title: "x"})
	if !errors.Is(err, context.Canceled) || calls != 2 || written >= len(src) {
		t.Fatalf("error=%v, output=%d/%d bytes, writes=%d", err, written, len(src), calls)
	}
}

type writerFunc func([]byte) (int, error)

func (w writerFunc) Write(b []byte) (int, error) { return w(b) }

func writeForTest(t *testing.T, format string, src []byte, fields Fields) []byte {
	t.Helper()
	var out bytes.Buffer
	before := bytes.Clone(src)
	if err := Write(context.Background(), &out, bytes.NewReader(src), format, fields); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(src, before) {
		t.Fatal("input bytes changed")
	}
	return out.Bytes()
}

func readTags(t *testing.T, b []byte) tag.Metadata {
	t.Helper()
	m, err := tag.ReadFrom(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func assertFields(t *testing.T, got tag.Metadata, want Fields, mime string) {
	t.Helper()
	if got.Title() != want.Title || got.Artist() != want.Artist || got.Album() != want.Album {
		t.Errorf("tags: %q / %q / %q", got.Title(), got.Artist(), got.Album())
	}
	if pic := got.Picture(); pic == nil || pic.Type != "Cover (front)" || pic.MIMEType != mime || !bytes.Equal(pic.Data, want.Cover) {
		t.Error("wrong front picture")
	}
}

func testImage(t *testing.T, format string) []byte {
	t.Helper()
	var b bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(1, 1, color.RGBA{R: 123, A: 255})
	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&b, img, nil)
	} else {
		err = png.Encode(&b, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func silentMP3(count int) []byte {
	// MPEG-1 Layer III、128 kbps、44.1 kHz 的静音帧长 417 字节。
	f := make([]byte, 417)
	copy(f, []byte{0xff, 0xfb, 0x90, 0x64})
	return bytes.Repeat(f, count)
}

func mp3Payload(t *testing.T, b []byte) []byte {
	t.Helper()
	if len(b) < 10 || string(b[:3]) != "ID3" {
		t.Fatal("missing ID3v2 header")
	}
	end := 10
	for i, v := range b[6:10] {
		end += int(v) << (7 * (3 - i))
	}
	if end > len(b) {
		t.Fatal("ID3v2 header points beyond file")
	}
	return b[end:]
}

func testID3(version byte, frames ...[]byte) []byte {
	body := bytes.Join(frames, nil)
	n := len(body)
	h := []byte{'I', 'D', '3', version, 0, 0, byte(n>>21) & 127, byte(n>>14) & 127, byte(n>>7) & 127, byte(n) & 127}
	return append(h, body...)
}

func testFrame(version byte, id string, data []byte) []byte {
	n := len(data)
	h := make([]byte, 10)
	copy(h, id)
	if version == 4 {
		copy(h[4:], []byte{byte(n>>21) & 127, byte(n>>14) & 127, byte(n>>7) & 127, byte(n) & 127})
	} else {
		binary.BigEndian.PutUint32(h[4:], uint32(n))
	}
	return append(h, data...)
}

func silentFLAC(t *testing.T, blocks ...*meta.Block) []byte {
	t.Helper()
	var b bytes.Buffer
	enc, err := flac.NewEncoder(&b, &meta.StreamInfo{
		BlockSizeMin: 16, BlockSizeMax: 16, SampleRate: 44100, NChannels: 1, BitsPerSample: 16, NSamples: 16,
	}, blocks...)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.WriteFrame(&frame.Frame{
		Header:    frame.Header{HasFixedBlockSize: true, BlockSize: 16, SampleRate: 44100, Channels: frame.ChannelsMono, BitsPerSample: 16},
		Subframes: []*frame.Subframe{{SubHeader: frame.SubHeader{Pred: frame.PredConstant}, Samples: make([]int32, 16), NSamples: 16}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := enc.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func testPictureBlock(typ uint32, mime string, data []byte) *meta.Block {
	return &meta.Block{Header: meta.Header{Type: meta.TypePicture, Length: 1}, Body: &meta.Picture{
		Type: typ, MIME: mime, Width: 3, Height: 2, Depth: 24, Data: data,
	}}
}

func flacPayload(t *testing.T, b []byte) ([]byte, []*meta.Block) {
	t.Helper()
	r := bytes.NewReader(b)
	if _, err := r.Seek(4, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	var blocks []*meta.Block
	for {
		block, err := meta.Parse(r)
		if err != nil {
			t.Fatal(err)
		}
		blocks = append(blocks, block)
		if block.IsLast {
			return b[len(b)-r.Len():], blocks
		}
	}
}
