package app

import (
	"encoding/binary"
	"math"
	"testing"
)

// 混音格式的标签、位深与 EXTENSIBLE 子格式要映射成对应样本写法，认不出
// 的写法要报错，而不是把字节当浮点读。
func TestSampleKindOf(t *testing.T) {
	cases := []struct {
		tag, bits uint16
		sub       uint32
		want      sampleKind
		ok        bool
	}{
		{waveFormatFloat, 32, 0, kindFloat32, true},
		{waveFormatPCM, 16, 0, kindInt16, true},
		{waveFormatPCM, 24, 0, kindInt24, true},
		{waveFormatPCM, 32, 0, kindInt32, true},
		{waveFormatExtensible, 32, subFormatFloat, kindFloat32, true},
		{waveFormatExtensible, 16, subFormatPCM, kindInt16, true},
		{waveFormatFloat, 16, 0, 0, false},
		{waveFormatPCM, 8, 0, 0, false},
		{0x1234, 32, 0, 0, false},
	}
	for _, tc := range cases {
		got, err := sampleKindOf(tc.tag, tc.bits, tc.sub)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Errorf("tag %#x bits %d sub %d = %v, %v", tc.tag, tc.bits, tc.sub, got, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("tag %#x bits %d sub %d accepted as %v", tc.tag, tc.bits, tc.sub, got)
		}
	}
}

// 交错的多声道样本要平均成 mono，浮点与整数样本都要归一化到同一范围。
func TestDecodeLoopbackFrames(t *testing.T) {
	// float32 立体声：左 0.5，右 0.25，下混 0.375。
	var f32data []byte
	for i := 0; i < 4; i++ {
		f32data = appendU32(f32data, math.Float32bits(0.5))
		f32data = appendU32(f32data, math.Float32bits(0.25))
	}
	got := decodeLoopbackFrames(f32data, mixFormat{channels: 2, kind: kindFloat32})
	if len(got) != 4 {
		t.Fatalf("float32: got %d frames", len(got))
	}
	for _, v := range got {
		if math.Abs(float64(v)-0.375) > 1e-6 {
			t.Fatalf("float32 mix = %v", v)
		}
	}

	// int16 单声道：满幅与半幅。
	data := []byte{0x00, 0x40, 0xff, 0x7f, 0x00, 0x80} // 16384, 32767, -32768
	got = decodeLoopbackFrames(data, mixFormat{channels: 1, kind: kindInt16})
	if len(got) != 3 || math.Abs(float64(got[0])-0.5) > 1e-6 || math.Abs(float64(got[1])-32767.0/32768) > 1e-6 || got[2] != -1 {
		t.Fatalf("int16 = %v", got)
	}

	// int24 单声道：正负两端与符号扩展。
	data = []byte{0x00, 0x00, 0x40, 0xff, 0xff, 0x7f, 0x00, 0x00, 0x80} // 0x400000, 0x7fffff, -0x800000
	got = decodeLoopbackFrames(data, mixFormat{channels: 1, kind: kindInt24})
	if len(got) != 3 || math.Abs(float64(got[0])-0.5) > 1e-6 || got[2] != -1 {
		t.Fatalf("int24 = %v", got)
	}

	// int32 单声道：负半幅。
	data = make([]byte, 4)
	binary.LittleEndian.PutUint32(data, uint32(1<<31))
	got = decodeLoopbackFrames(data, mixFormat{channels: 1, kind: kindInt32})
	if len(got) != 1 || got[0] != -1 {
		t.Fatalf("int32 = %v", got)
	}

	// 认不出或不完整的帧不返回数据。
	if got := decodeLoopbackFrames(f32data, mixFormat{channels: 0, kind: kindFloat32}); got != nil {
		t.Fatalf("zero channels gave %v", got)
	}
	if got := decodeLoopbackFrames([]byte{1, 2, 3}, mixFormat{channels: 2, kind: kindFloat32}); len(got) != 0 {
		t.Fatalf("partial frame gave %v", got)
	}
}

func appendU32(b []byte, v uint32) []byte {
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], v)
	return append(b, buf[:]...)
}
