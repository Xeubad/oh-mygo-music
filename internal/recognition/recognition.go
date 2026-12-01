// Package recognition turns a short recording into song candidates: the
// NetEase audio fingerprint of the clip, and what the match service says it
// is. It is the desktop version of what the Android app does, with the
// fingerprint computed in Go rather than in a WebView.
package recognition

import (
	"context"
	"errors"
	"fmt"
	"math"

	ncm "github.com/XiaoMengXinX/NeteaseCloudMusic-Audio-Recognize-Reverse"
)

const (
	// SampleRate is the rate the fingerprint takes its input at.
	SampleRate = 8000
	// Seconds is how much audio a fingerprint covers, as the Android app
	// records. More audio is not better here: the service takes a clip.
	Seconds = 3
	// Samples is what a fingerprint's input takes: 3 seconds at 8 kHz.
	Samples = SampleRate * Seconds

	// Service is the ID of the recognition service candidates come from.
	// It is metadata about where a candidate was found, never a source ID.
	Service = "netease"
)

// Candidate is a song the service recognized, as it described it. It is not a
// music.Track: an ID here means something to the service only, and a source's
// own ID has to be found by searching for the song.
type Candidate struct {
	Service    string   `json:"service"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Artists    []string `json:"artists,omitempty"`
	Album      string   `json:"album,omitempty"`
	DurationMS int64    `json:"durationMs,omitempty"`
}

// Errors callers tell apart. Any other error is a failure to ask, which the
// panel shows as a problem rather than as "no match".
var (
	// ErrNoMatch says the service answered, and knew no song.
	ErrNoMatch = errors.New("recognition: no match")
	// ErrBadAudio says the clip is not the shape a fingerprint takes.
	ErrBadAudio = errors.New("recognition: bad audio")
)

// Fingerprint returns the NetEase fingerprint (the service's rawdata field)
// of exactly Samples of 8 kHz mono PCM, and the duration field to send with
// it. The input is checked here rather than left to the fingerprint code,
// whose only failure modes would be a panic or a fingerprint of silence.
func Fingerprint(ctx context.Context, pcm []float32) (rawdata string, duration int, err error) {
	if len(pcm) != Samples {
		return "", 0, fmt.Errorf("%w: need %d samples, got %d", ErrBadAudio, Samples, len(pcm))
	}
	for i, v := range pcm {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return "", 0, fmt.Errorf("%w: sample %d is not finite", ErrBadAudio, i)
		}
	}
	fp, info, err := ncm.FingerprintAdaptive(ctx, pcm, SampleRate, 0, Seconds)
	if err != nil {
		return "", 0, err
	}
	if info.Duration != Seconds || info.Used != Seconds {
		return "", 0, fmt.Errorf("%w: fingerprinted %.1fs as %ds", ErrBadAudio, info.Used, info.Duration)
	}
	return fp, info.Duration, nil
}

// ResampleToFingerprint turns mono PCM at rate into the Samples a fingerprint
// takes, by the linear interpolation the Android app's AudioResampler uses.
// It refuses what a fingerprint cannot use instead of padding it.
func ResampleToFingerprint(pcm []float32, rate int) ([]float32, error) {
	if rate < SampleRate || rate > 192000 {
		return nil, fmt.Errorf("%w: unsupported sample rate %d", ErrBadAudio, rate)
	}
	if len(pcm) == 0 {
		return nil, fmt.Errorf("%w: no samples", ErrBadAudio)
	}
	for i, v := range pcm {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return nil, fmt.Errorf("%w: sample %d is not finite", ErrBadAudio, i)
		}
	}
	// The last output sample reads up to a whole input step past its start:
	// a clip shorter than that cannot fill 3 seconds without inventing audio.
	step := float64(rate) / SampleRate
	need := int(math.Ceil((Samples-1)*step)) + 1
	if len(pcm) < need {
		return nil, fmt.Errorf("%w: %d samples at %d Hz is less than %d seconds", ErrBadAudio, len(pcm), rate, Seconds)
	}
	out := make([]float32, Samples)
	for i := range out {
		pos := float64(i) * step
		j := int(pos)
		frac := pos - float64(j)
		if j+1 < len(pcm) {
			out[i] = float32(float64(pcm[j])*(1-frac) + float64(pcm[j+1])*frac)
		} else {
			out[i] = pcm[j]
		}
	}
	return out, nil
}

// silencePeak is the peak below which a clip is taken as "nothing was heard":
// about -60 dBFS. Anything quieter is not useful to a fingerprint, so the
// panel says so instead of asking the service about silence.
const silencePeak = 1e-3

// Silent says a clip is too quiet to hold anything a listener meant to
// recognize. An empty clip counts as silent.
func Silent(pcm []float32) bool {
	for _, v := range pcm {
		if math.Abs(float64(v)) >= silencePeak {
			return false
		}
	}
	return true
}
