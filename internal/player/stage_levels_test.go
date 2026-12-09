package player

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 离线频谱要跟着音频走：有声段有能量，静音段回落到接近零。
func TestAnalyzeStageLevelsFollowsAudio(t *testing.T) {
	const rate = 44100
	frames := rate * 3
	samples := make([]int16, frames*2)
	for i := 0; i < rate*2; i++ { // 前 2 秒 440Hz，后 1 秒静音
		v := int16(math.Sin(2*math.Pi*440*float64(i)/rate) * 0.5 * 32767)
		samples[i*2], samples[i*2+1] = v, v
	}
	path := filepath.Join(t.TempDir(), "test.wav")
	if err := os.WriteFile(path, wavBytes(rate, samples), 0o644); err != nil {
		t.Fatal(err)
	}
	levels, err := AnalyzeStageLevels(path, 10, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(levels) != 30 {
		t.Fatalf("got %d frames, want 30", len(levels))
	}
	if peak(levels[:10]) < 0.1 {
		t.Fatalf("the tone has no energy: peak %f", peak(levels[:10]))
	}
	// 2 秒处的 FFT 窗口还压着最后一点声音，留 0.3 秒的边界。
	if peak(levels[23:]) > 0.05 {
		t.Fatalf("the silence still has energy: peak %f", peak(levels[20:]))
	}
}

func peak(levels [][Bands]float32) float32 {
	var max float32
	for _, bands := range levels {
		for _, v := range bands {
			if v > max {
				max = v
			}
		}
	}
	return max
}

func wavBytes(rate int, samples []int16) []byte {
	data := make([]byte, len(samples)*2)
	for i, v := range samples {
		binary.LittleEndian.PutUint16(data[i*2:], uint16(v))
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1))
	binary.Write(&b, binary.LittleEndian, uint16(2))
	binary.Write(&b, binary.LittleEndian, uint32(rate))
	binary.Write(&b, binary.LittleEndian, uint32(rate*2*2))
	binary.Write(&b, binary.LittleEndian, uint16(4))
	binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}
