package recognition

import (
	"context"
	"math"
	"testing"
)

// sine returns seconds of mono PCM at rate.
func sine(rate int, seconds float64, hz, amp float64) []float32 {
	n := int(float64(rate) * seconds)
	pcm := make([]float32, n)
	for i := range pcm {
		pcm[i] = float32(math.Sin(2*math.Pi*hz*float64(i)/float64(rate)) * amp)
	}
	return pcm
}

// The same 3 seconds of synthetic audio always fingerprint the same way, and
// different audio does not: the panel can ask again without a different answer.
func TestFingerprintIsStable(t *testing.T) {
	pcm := sine(SampleRate, Seconds, 440, 0.5)
	first, duration, err := Fingerprint(context.Background(), pcm)
	if err != nil {
		t.Fatal(err)
	}
	if duration != Seconds {
		t.Fatalf("duration = %d, want %d", duration, Seconds)
	}
	if len(first) <= 64 {
		t.Fatalf("fingerprint is %d bytes", len(first))
	}
	for i := 0; i < 3; i++ {
		again, _, err := Fingerprint(context.Background(), pcm)
		if err != nil {
			t.Fatal(err)
		}
		if again != first {
			t.Fatalf("run %d differs", i)
		}
	}
	other, _, err := Fingerprint(context.Background(), sine(SampleRate, Seconds, 880, 0.5))
	if err != nil {
		t.Fatal(err)
	}
	if other == first {
		t.Fatal("two different clips fingerprint alike")
	}
}

// A clip that is not 3 seconds, or holds a value no sample can, is refused
// rather than padded or passed into the transform.
func TestFingerprintRefusesBadAudio(t *testing.T) {
	if _, _, err := Fingerprint(context.Background(), sine(SampleRate, 2, 440, 0.5)); err == nil {
		t.Fatal("2 seconds accepted")
	}
	pcm := sine(SampleRate, Seconds, 440, 0.5)
	pcm[17] = float32(math.NaN())
	if _, _, err := Fingerprint(context.Background(), pcm); err == nil {
		t.Fatal("NaN accepted")
	}
	pcm[17] = float32(math.Inf(1))
	if _, _, err := Fingerprint(context.Background(), pcm); err == nil {
		t.Fatal("Infinity accepted")
	}
}

// Resampling keeps the samples a full 3 seconds needs, and does not invent
// the rest of a clip that is shorter.
func TestResampleToFingerprint(t *testing.T) {
	pcm := sine(48000, Seconds, 440, 0.5)
	out, err := ResampleToFingerprint(pcm, 48000)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != Samples {
		t.Fatalf("resampled %d samples, want %d", len(out), Samples)
	}
	peak := 0.0
	for _, v := range out {
		peak = math.Max(peak, math.Abs(float64(v)))
	}
	if math.Abs(peak-0.5) > 0.05 {
		t.Fatalf("peak %v, want the input's 0.5 kept", peak)
	}
	// 3 秒缺得太多的片段补不齐最后一项，必须报错而不是补静音。
	if _, err := ResampleToFingerprint(sine(48000, 2.99, 440, 0.5), 48000); err == nil {
		t.Fatal("short clip accepted")
	}
	for _, rate := range []int{0, 4000, 400000} {
		if _, err := ResampleToFingerprint(pcm, rate); err == nil {
			t.Fatalf("rate %d accepted", rate)
		}
	}
}

// 静音判定按峰值：空片段、全零和低于门限的片段都算没听到，正常音量不算。
func TestSilent(t *testing.T) {
	if !Silent(nil) {
		t.Fatal("an empty clip is not silent")
	}
	if !Silent(make([]float32, 100)) {
		t.Fatal("an all-zero clip is not silent")
	}
	quiet := make([]float32, 100)
	quiet[50] = 0.0015
	if Silent(quiet) {
		t.Fatal("a clip above the threshold was taken for silence")
	}
	if Silent([]float32{0, -0.5, 0}) {
		t.Fatal("a loud clip was taken for silence")
	}
}
