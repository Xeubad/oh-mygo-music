package player

import (
	"io"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
)

// toneDecoder 是一段内存里的正弦波，用来量变速后的长度和音高。
type toneDecoder struct {
	rate, channels int
	samples        []float32
	pos            int64
}

func newToneDecoder(rate, seconds int, hz float64) *toneDecoder {
	frames := rate * seconds
	samples := make([]float32, frames*2)
	for i := 0; i < frames; i++ {
		v := float32(0.5 * math.Sin(2*math.Pi*hz*float64(i)/float64(rate)))
		samples[i*2], samples[i*2+1] = v, v
	}
	return &toneDecoder{rate: rate, channels: 2, samples: samples}
}

func (d *toneDecoder) SampleRate() int { return d.rate }
func (d *toneDecoder) Channels() int   { return d.channels }
func (d *toneDecoder) Len() int64      { return int64(len(d.samples) / d.channels) }
func (d *toneDecoder) SetPosition(frame int64) error {
	d.pos = max(frame, 0)
	return nil
}
func (d *toneDecoder) Read(out []float32) (int, error) {
	if d.pos >= d.Len() {
		return 0, io.EOF
	}
	frames := min(int64(len(out)/d.channels), d.Len()-d.pos)
	copy(out, d.samples[d.pos*int64(d.channels):(d.pos+frames)*int64(d.channels)])
	d.pos += frames
	return int(frames) * d.channels, nil
}

func readAll(t *testing.T, dec audio.Decoder) []float32 {
	t.Helper()
	var all []float32
	buf := make([]float32, 2048)
	for {
		n, err := dec.Read(buf)
		all = append(all, buf[:n]...)
		if err == io.EOF {
			return all
		}
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if n == 0 {
			t.Fatal("read made no progress")
		}
	}
}

// frequency 数左声道正向上穿零的次数，换算成赫兹。
func frequency(pcm []float32, rate int) float64 {
	frames := len(pcm) / 2
	if frames == 0 {
		return 0
	}
	crossings := 0
	for i := 1; i < frames; i++ {
		if pcm[(i-1)*2] <= 0 && pcm[i*2] > 0 {
			crossings++
		}
	}
	return float64(crossings) / (float64(frames) / float64(rate))
}

func TestSpeedDecoderKeepsPitchAndScalesLength(t *testing.T) {
	const rate, seconds, hz = 48000, 2, 440.0
	for _, speed := range []float64{0.5, 1.5, 2, 3} {
		dec := newSpeedDecoder(newToneDecoder(rate, seconds, hz), speed)
		pcm := readAll(t, dec)
		frames := len(pcm) / 2
		want := int(float64(rate*seconds) / speed)
		if diff := frames - want; diff < -2*dec.hop || diff > 2*dec.hop {
			t.Errorf("speed %v: %d frames, want about %d", speed, frames, want)
		}
		if got := frequency(pcm, rate); math.Abs(got-hz) > 15 {
			t.Errorf("speed %v: pitch %.1f Hz, want %.0f", speed, got, hz)
		}
		if got := dec.Len(); got != int64(want) {
			t.Errorf("speed %v: Len %d, want %d", speed, got, want)
		}
	}
}

func TestSpeedDecoderSeeksInContentTime(t *testing.T) {
	const rate, seconds, hz = 48000, 2, 440.0
	dec := newSpeedDecoder(newToneDecoder(rate, seconds, hz), 2)
	if err := dec.SetPosition(rate); err != nil {
		t.Fatal(err)
	}
	buf := make([]float32, rate/2*2)
	n, err := dec.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	if got := frequency(buf[:n], rate); math.Abs(got-hz) > 15 {
		t.Errorf("after seek: pitch %.1f Hz, want %.0f", got, hz)
	}
}

type positionOutput struct {
	position, duration time.Duration
	sought             time.Duration
}

func (o *positionOutput) Play()                           {}
func (o *positionOutput) Pause()                          {}
func (o *positionOutput) Close()                          {}
func (o *positionOutput) Seek(at time.Duration)           { o.sought = at }
func (o *positionOutput) Position() time.Duration         { return o.position }
func (o *positionOutput) Duration() time.Duration         { return o.duration }
func (o *positionOutput) Playing() bool                   { return true }
func (o *positionOutput) OnEnd(func()) func()             { return func() {} }
func (o *positionOutput) SetVolume(float64) *audio.Player { return nil }

// 变速后的进度条、时长和定位都按内容时间算。
func TestSpeedOutputSpeaksContentTime(t *testing.T) {
	inner := &positionOutput{position: time.Second, duration: 2 * time.Second}
	out := &speedOutput{audioOutput: inner, speed: 2}
	if got := out.Position(); got != 2*time.Second {
		t.Errorf("Position %v, want 2s", got)
	}
	if got := out.Duration(); got != 4*time.Second {
		t.Errorf("Duration %v, want 4s", got)
	}
	out.Seek(time.Second)
	if inner.sought != 500*time.Millisecond {
		t.Errorf("sought %v, want 500ms", inner.sought)
	}
}
