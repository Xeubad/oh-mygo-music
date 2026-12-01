package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"time"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
	"mygo-music/internal/recognition"
)

// Listening for a song: one round at a time, started by the listener, three
// seconds of the microphone, the fingerprint computed here, and the service
// asked what it is. Nothing of the recording or the fingerprint is kept, and
// only a candidate the listener picks goes on to the app's search.
const (
	// recognitionSeconds is how much audio one round listens to. It is the
	// length the service's fingerprint takes, as the Android app records.
	recognitionSeconds = 3
	// recognitionCandidates is how many candidates a round shows.
	recognitionCandidates = 3
	// recognitionRoundTimeout bounds everything: preparing the host, the
	// permission, the clip, the fingerprint and the request.
	recognitionRoundTimeout = 60 * time.Second
	// recognitionCaptureTimeout bounds the clip itself: three seconds of
	// audio must arrive well within this, or the device is not delivering.
	recognitionCaptureTimeout = 8 * time.Second
)

// audioCapture records a clip and closes its recorder. Capture blocks until it
// has the clip or ctx ends; Close is safe to call more than once, and from any
// goroutine.
type audioCapture interface {
	Capture(ctx context.Context, seconds int, progress func(done float32)) (pcm []float32, rate int, err error)
	Close()
}

// recognitionClient asks what a fingerprint is.
type recognitionClient interface {
	Recognize(ctx context.Context, rawdata string, duration, limit int) ([]recognition.Candidate, error)
}

// recPhase is where a round is.
type recPhase int

const (
	recIdle recPhase = iota
	// recListening is the microphone being read, and the panel counting down.
	recListening
	// recMatching is the fingerprint computed, and the service asked.
	recMatching
	// recDone is an answer: candidates, or none.
	recDone
	// recFailed is a round that could not ask, or could not be understood.
	recFailed
)

// recFailure says why a round failed, for the panel's sentence.
type recFailure int

const (
	recOK recFailure = iota
	recHost
	recDevice
	recFormat
	recTimeout
	recService
)

// errRecognitionHost says the system has no web view to run the recorder in.
var errRecognitionHost = errors.New("recognition: no web view on this system")

// errRecognitionSystem says the system's output mix could not be captured.
// 与识曲服务失败分开，面板才能给出这一路的提示。
var errRecognitionSystem = errors.New("recognition: system audio unavailable")

// recognitionState is the panel and the round behind it. Main thread only.
type recognitionState struct {
	open       bool
	phase      recPhase
	internal   bool // 识别的是应用内正在播放的音频，而不是周围的声音
	noMatch    bool
	failure    recFailure
	candidates []recognition.Candidate
	progress   float32 // the part of the clip heard, 0 to 1
	gen        uint64  // the round this state is of; older ones can't change it
	cancel     context.CancelFunc
}

// recognitionAvailable says whether this build and system offer the entry.
// Windows is the first platform; elsewhere the entry does not exist.
func recognitionAvailable() bool { return runtime.GOOS == "windows" }

// newRecognitionCapture returns the recorder of a round, and whether it is
// the app's own playing audio rather than the room. 应用正在放歌时直接读
// 播放中的音频：不用停播，也不占用麦克风；取不到时（比如源在别的
// 应用里播放）才退回麦克风。
func (a *app) newRecognitionCapture() (audioCapture, bool, error) {
	if !recognitionAvailable() {
		return nil, false, errors.New("recognition: not supported on this system")
	}
	internal := a.pl != nil && a.pl.Playing()
	if a.recognitionCapture != nil {
		capture, err := a.recognitionCapture()
		return capture, internal, err
	}
	if internal {
		src, err := a.pl.OpenAudio()
		if err == nil {
			return &playerCapture{src: src, from: recognitionFrom(a.pl)}, true, nil
		}
	}
	capture, err := newWebViewCapture()
	return capture, false, err
}

// recognitionFrom is where the clip of the playing song starts: at the
// position playing, or earlier when the song has less than the clip left.
// 从当前位置往后读，快结束时退一点，保证 3 秒完整。
func recognitionFrom(pl *player.Player) time.Duration {
	from := pl.Position()
	if d := pl.Duration(); d > 0 && from+recognitionSeconds*time.Second > d {
		from = max(d-recognitionSeconds*time.Second, 0)
	}
	return from
}

// playerCapture is the app's own sound: a second decoder of the download
// playing, from where playback was, mixed down to mono. 它只读同一首歌的
// 下载，不暂停也不改变播放；因此不会把两首歌的音频拼进一个指纹。
type playerCapture struct {
	src  player.Audio
	from time.Duration
	once sync.Once
}

// Capture reads the clip from the shared download. Read waits for what has
// not come in yet, so a streaming source takes as long as the network needs.
func (c *playerCapture) Capture(ctx context.Context, seconds int, progress func(done float32)) ([]float32, int, error) {
	rate, channels := c.src.SampleRate(), c.src.Channels()
	if rate <= 0 || channels <= 0 {
		return nil, 0, errors.New("recognition: the player gave no audio format")
	}
	if err := c.src.SetPosition(int64(c.from.Seconds() * float64(rate))); err != nil {
		return nil, 0, fmt.Errorf("recognition: %w", err)
	}
	want := rate * seconds // 单声道样本数
	pcm := make([]float32, 0, want)
	buf := make([]float32, 8192*channels)
	for len(pcm) < want {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		n, err := c.src.Read(buf)
		// 交错的多声道样本取平均，和采集页面的混音一致。
		for i := 0; i+channels <= n; i += channels {
			var sum float32
			for j := 0; j < channels; j++ {
				sum += buf[i+j]
			}
			pcm = append(pcm, sum/float32(channels))
		}
		if progress != nil {
			progress(min(float32(len(pcm))/float32(want), 1))
		}
		if err != nil {
			if len(pcm) >= want {
				break
			}
			if errors.Is(err, io.EOF) {
				// 歌在 3 秒内结束了，凑不出指纹。
				return nil, 0, fmt.Errorf("%w: the song ended", recognition.ErrBadAudio)
			}
			return nil, 0, err
		}
	}
	return pcm[:want], rate, nil
}

// Close lets the shared download go; playback keeps its own.
func (c *playerCapture) Close() {
	c.once.Do(func() { _ = c.src.Close() })
}

// recognitionMatcher returns the client that asks the service.
func (a *app) recognitionMatcher() recognitionClient {
	if a.recognitionClient != nil {
		return a.recognitionClient
	}
	return recognition.NewClient()
}

// startRecognition begins a round: one at a time, and only when the listener
// asked. A round in progress is not restarted; the panel simply stays.
func (a *app) startRecognition() {
	if !recognitionAvailable() {
		return
	}
	if a.recognition.open {
		return
	}
	a.stopRecognition()
	a.recognition.gen++
	gen := a.recognition.gen
	ctx, cancel := context.WithTimeout(context.Background(), recognitionRoundTimeout)
	// 采集器在主线程上建好：它要读播放器的状态，而之后只在它自己的 goroutine 里用。
	capture, internal, err := a.newRecognitionCapture()
	if err != nil {
		failure := recDevice
		if errors.Is(err, errRecognitionHost) {
			failure = recHost
		}
		a.recognition = recognitionState{open: true, phase: recFailed, failure: failure, gen: gen}
		cancel()
		return
	}
	a.recognition = recognitionState{open: true, phase: recListening, gen: gen, cancel: cancel, internal: internal}
	// 内录时音乐照常播放；只有退回麦克风采集时才需要停声，
	// 结束后不自动续播，免得覆盖期间用户的播放操作。
	if !internal && a.pl != nil && a.pl.Playing() {
		a.pl.PauseForPreview()
	}
	go a.runRecognition(ctx, gen, capture)
}

// runRecognition is one round, off the main thread. Every answer is posted
// back with its generation: a round the listener stopped cannot change the
// panel or start anything else.
func (a *app) runRecognition(ctx context.Context, gen uint64, capture audioCapture) {
	defer capture.Close()
	cctx, cancel := context.WithTimeout(ctx, recognitionCaptureTimeout)
	pcm, rate, err := capture.Capture(cctx, recognitionSeconds, func(done float32) {
		a.post(func() {
			if a.recognition.gen != gen || !a.recognition.open {
				return
			}
			a.recognition.progress = done
		})
	})
	cancel()
	if err != nil {
		a.post(func() { a.failRecognition(gen, recognitionFailureOf(err)) })
		return
	}
	clip, err := recognition.ResampleToFingerprint(pcm, rate)
	if err != nil {
		a.post(func() { a.failRecognition(gen, recFormat) })
		return
	}
	a.post(func() {
		if a.recognition.gen != gen || !a.recognition.open {
			return
		}
		a.recognition.phase = recMatching
		a.recognition.progress = 1
	})
	rawdata, duration, err := recognition.Fingerprint(ctx, clip)
	if err != nil {
		a.post(func() { a.failRecognition(gen, recognitionFailureOf(err)) })
		return
	}
	candidates, err := a.recognitionMatcher().Recognize(ctx, rawdata, duration, recognitionCandidates)
	a.post(func() { a.finishRecognition(gen, candidates, err) })
}

// finishRecognition shows what the service answered, unless that round was
// stopped meanwhile.
func (a *app) finishRecognition(gen uint64, candidates []recognition.Candidate, err error) {
	if a.recognition.gen != gen || !a.recognition.open {
		return
	}
	switch {
	case errors.Is(err, recognition.ErrNoMatch):
		a.recognition.phase, a.recognition.noMatch = recDone, true
	case err != nil:
		a.failRecognition(gen, recognitionFailureOf(err))
	default:
		a.recognition.phase, a.recognition.candidates = recDone, candidates
	}
}

// failRecognition ends a round in a failure the panel can explain.
func (a *app) failRecognition(gen uint64, failure recFailure) {
	if a.recognition.gen != gen || !a.recognition.open {
		return
	}
	a.recognition.phase, a.recognition.failure = recFailed, failure
}

// recognitionFailureOf sorts an error into what the panel says about it.
func recognitionFailureOf(err error) recFailure {
	switch {
	case errors.Is(err, context.Canceled):
		return recDevice
	case errors.Is(err, context.DeadlineExceeded):
		return recTimeout
	case errors.Is(err, recognition.ErrBadAudio):
		return recFormat
	default:
		return recService
	}
}

// stopRecognition ends the round, if any, and closes the panel. It forgets
// the round before stopping it, so an answer on its way is dropped rather
// than shown; the recorder releases itself in its own goroutine.
func (a *app) stopRecognition() {
	a.recognition.gen++
	if a.recognition.cancel != nil {
		a.recognition.cancel()
	}
	a.recognition = recognitionState{}
}

// recognitionPlaybackChanged stops a round listening when the listener starts
// playing again: their action wins over the round, which was told to pause.
// A round asking the service is left to finish: the microphone is already
// released, and its answer does not play anything.
func (a *app) recognitionPlaybackChanged() {
	if a.recognition.open && a.recognition.phase == recListening && a.pl != nil && a.pl.Playing() {
		a.stopRecognition()
	}
}

// searchRecognitionCandidate searches the app's sources for the song a
// candidate names, as the listener asked: the candidate's ID means nothing
// to a source, and its version has to be one the listener picks.
func (a *app) searchRecognitionCandidate(cand recognition.Candidate) {
	src := a.recognitionSearchSource()
	if src == "" {
		a.toast = T("No source can search for songs. Add or enable one first.")
		return
	}
	query := strings.TrimSpace(cand.Name + " " + strings.Join(cand.Artists, " "))
	if query == "" {
		return
	}
	a.stopRecognition()
	a.searchFor(route{page: pageSearch, src: src, query: query, kind: music.SearchTracks})
}

// recognitionSearchSource is the source a candidate's search goes to: the
// active one if it searches, else the first that does. It never changes the
// active source or the listener's SearchAll setting.
func (a *app) recognitionSearchSource() string {
	if a.library != nil && a.can("search") {
		return a.library.id
	}
	for _, lib := range a.libs {
		if lib.can("search") {
			return lib.id
		}
	}
	return ""
}
