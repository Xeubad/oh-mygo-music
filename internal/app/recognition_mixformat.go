package app

import (
	"encoding/binary"
	"errors"
	"math"
)

// 系统声音回环拿到的是 WASAPI 混音格式下的交错 PCM。这里只做格式解析与
// 下混，不碰设备，因此可以脱离 Windows 单独测试。

// WAVE 格式标签，以及 EXTENSIBLE 子格式 GUID 的 Data1。
const (
	waveFormatPCM        = 0x0001
	waveFormatFloat      = 0x0003
	waveFormatExtensible = 0xFFFE
	subFormatPCM         = 0x0001
	subFormatFloat       = 0x0003
)

// sampleKind 是一种样本在内存里的写法。
type sampleKind int

const (
	kindFloat32 sampleKind = iota + 1
	kindInt16
	kindInt24
	kindInt32
)

// size 是一个样本占的字节数。
func (k sampleKind) size() int {
	switch k {
	case kindFloat32, kindInt32:
		return 4
	case kindInt16:
		return 2
	case kindInt24:
		return 3
	}
	return 0
}

// errMixFormat 表示混音格式不是这里能解的写法。
var errMixFormat = errors.New("recognition: unsupported audio format")

// mixFormat 是一段回环数据的格式。
type mixFormat struct {
	rate     int
	channels int
	kind     sampleKind
}

// sampleKindOf 把格式标签、位深和 EXTENSIBLE 子格式映射成样本写法。
// WASAPI 共享模式的混音格式通常是 32 位浮点，偶尔是 16/24/32 位整数。
func sampleKindOf(tag, bits uint16, subFormat uint32) (sampleKind, error) {
	effective := tag
	if tag == waveFormatExtensible {
		// 子格式 GUID 的 Data1 才是真正的标签。
		effective = uint16(subFormat)
	}
	switch {
	case effective == waveFormatFloat && bits == 32:
		return kindFloat32, nil
	case effective == waveFormatPCM && bits == 16:
		return kindInt16, nil
	case effective == waveFormatPCM && bits == 24:
		return kindInt24, nil
	case effective == waveFormatPCM && bits == 32:
		return kindInt32, nil
	}
	return 0, errMixFormat
}

// decodeLoopbackFrames 把交错 PCM 下混成 mono float32，和采集页面的混音一致。
func decodeLoopbackFrames(data []byte, format mixFormat) []float32 {
	size := format.kind.size()
	if size == 0 || format.channels <= 0 {
		return nil
	}
	frameBytes := size * format.channels
	frames := len(data) / frameBytes
	out := make([]float32, 0, frames)
	for f := 0; f < frames; f++ {
		base := f * frameBytes
		var sum float32
		for c := 0; c < format.channels; c++ {
			sum += sampleAt(format.kind, data[base+c*size:])
		}
		out = append(out, sum/float32(format.channels))
	}
	return out
}

// sampleAt 读一个小端样本并归一化到 -1…1。
func sampleAt(kind sampleKind, b []byte) float32 {
	switch kind {
	case kindFloat32:
		return math.Float32frombits(binary.LittleEndian.Uint32(b))
	case kindInt16:
		return float32(int16(binary.LittleEndian.Uint16(b))) / 32768
	case kindInt24:
		v := int32(b[0]) | int32(b[1])<<8 | int32(b[2])<<16
		if v&0x800000 != 0 {
			v |= ^0xFFFFFF // 24 位有符号数扩展成 32 位
		}
		return float32(v) / 8388608
	case kindInt32:
		return float32(int32(binary.LittleEndian.Uint32(b))) / 2147483648
	}
	return 0
}
