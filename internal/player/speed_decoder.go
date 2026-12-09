package player

import (
	"io"
	"math"
	"time"

	"github.com/egoist/mygo/audio"
)

// speedOutput 把底层播放器的输出时间换算成内容时间：变速后设备读一帧
// 只前进 speed 个内容帧，进度条、续播和歌词都必须看到内容时间。
type speedOutput struct {
	audioOutput
	speed float64
}

func (o *speedOutput) Position() time.Duration {
	return time.Duration(float64(o.audioOutput.Position()) * o.speed)
}

func (o *speedOutput) Duration() time.Duration {
	if d := o.audioOutput.Duration(); d > 0 {
		return time.Duration(float64(d) * o.speed)
	}
	return 0
}

func (o *speedOutput) Seek(t time.Duration) {
	o.audioOutput.Seek(time.Duration(float64(t) / o.speed))
}

// speedDecoder 用 WSOLA 做变速不变调：按合成步长重叠相加，并在期望位置
// 附近找最相似的片段，避免语音被简单重采样变成尖细的“快进声”。
type speedDecoder struct {
	inner    audio.Decoder
	speed    float64
	rate     int
	channels int
	hop      int // 合成步长，10ms
	win      int // 分析窗，2 个步长
	search   int // 相似片段搜索半径，5ms

	window  []float32 // win 帧的 Hann 窗，按声道重复
	acc     []float32 // win 帧的重叠累加区
	chunk   []float32 // inner 读取缓冲
	buf     []float32 // inner 已读入的样本
	base    int64     // buf[0] 对应的内容帧号
	pos     int64     // 下一段期望起点
	prev    int64     // 上一段实际起点
	hasPrev bool
	inEOF   bool
	ended   bool
	err     error

	pending []float32
	read    int64 // 已交给调用方的帧数，用来对齐 Len
}

func newSpeedDecoder(inner audio.Decoder, speed float64) *speedDecoder {
	rate := inner.SampleRate()
	if rate <= 0 {
		rate = 48000
	}
	channels := max(inner.Channels(), 1)
	hop := max(rate/100, 1)
	win := hop * 2
	d := &speedDecoder{
		inner: inner, speed: speed, rate: rate, channels: channels,
		hop: hop, win: win, search: max(rate/200, 1),
		window: make([]float32, win*channels),
		acc:    make([]float32, win*channels),
		chunk:  make([]float32, 1024*channels),
	}
	for i := 0; i < win; i++ {
		w := float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(win-1)))
		for c := 0; c < channels; c++ {
			d.window[i*channels+c] = w
		}
	}
	return d
}

func (d *speedDecoder) SampleRate() int { return d.rate }
func (d *speedDecoder) Channels() int   { return d.channels }

func (d *speedDecoder) Len() int64 {
	if n := d.inner.Len(); n >= 0 {
		return int64(math.Round(float64(n) / d.speed))
	}
	return -1
}

func (d *speedDecoder) SetPosition(frame int64) error {
	if frame < 0 {
		frame = 0
	}
	if err := d.inner.SetPosition(frame); err != nil {
		return err
	}
	d.base, d.pos, d.prev = frame, frame, frame
	d.hasPrev = false
	d.inEOF, d.ended, d.err = false, false, nil
	d.read = 0
	d.pending = d.pending[:0]
	d.buf = d.buf[:0]
	clear(d.acc)
	return nil
}

func (d *speedDecoder) framesInBuf() int64 { return int64(len(d.buf) / d.channels) }

// sample 取内容帧 frame 的样本；越界补零，尾段也能完整重叠。
func (d *speedDecoder) sample(frame int64, channel int) float32 {
	i := frame - d.base
	if i < 0 || i >= d.framesInBuf() {
		return 0
	}
	return d.buf[i*int64(d.channels)+int64(channel)]
}

// ensure 让 buf 至少覆盖到内容帧 need。
func (d *speedDecoder) ensure(need int64) {
	if need <= d.base+d.framesInBuf() || d.inEOF || d.err != nil {
		return
	}
	chunk := d.chunk
	for d.base+d.framesInBuf() < need && !d.inEOF && d.err == nil {
		n, err := d.inner.Read(chunk)
		if n > 0 {
			d.buf = append(d.buf, chunk[:n]...)
		}
		if err != nil {
			if err == io.EOF {
				d.inEOF = true
			} else {
				d.err = err
			}
			break
		}
		if n == 0 {
			d.err = io.ErrNoProgress
		}
	}
}

// trim 丢掉已经用不到的历史样本；长音频不能把整首内容都留在内存里。
func (d *speedDecoder) trim() {
	keep := min(d.prev, d.pos) - int64(d.win+d.search)
	if keep <= d.base {
		return
	}
	drop := keep - d.base
	if drop > d.framesInBuf() {
		drop = d.framesInBuf()
	}
	if drop <= 0 {
		return
	}
	d.buf = d.buf[drop*int64(d.channels):]
	d.base += drop
}

// match 在期望起点附近找与上一段自然延续最相似的片段。
func (d *speedDecoder) match(expected int64) int64 {
	if !d.hasPrev {
		return expected
	}
	ref := d.prev + int64(d.hop)
	best, bestScore := expected, math.Inf(-1)
	for delta := -d.search; delta <= d.search; delta += max(d.search/8, 1) {
		cand := expected + int64(delta)
		if cand < 0 {
			continue
		}
		var score float64
		for i := 0; i < d.hop; i++ {
			for c := 0; c < min(d.channels, 2); c++ {
				score += float64(d.sample(ref+int64(i), c)) * float64(d.sample(cand+int64(i), c))
			}
		}
		if score > bestScore {
			best, bestScore = cand, score
		}
	}
	return best
}

// step 合成一个步长；没有更多内容时返回 false。
func (d *speedDecoder) step() bool {
	if d.ended {
		return false
	}
	expected := d.pos
	if end := d.inner.Len(); end >= 0 && expected >= end {
		d.flushTail()
		return false
	}
	cand := d.match(expected)
	d.ensure(cand + int64(d.win))
	for i := 0; i < d.win; i++ {
		for c := 0; c < d.channels; c++ {
			d.acc[i*d.channels+c] += d.sample(cand+int64(i), c) * d.window[i*d.channels+c]
		}
	}
	d.pending = append(d.pending, d.acc[:d.hop*d.channels]...)
	copy(d.acc, d.acc[d.hop*d.channels:])
	clear(d.acc[(d.win-d.hop)*d.channels:])
	d.prev, d.hasPrev = cand, true
	// 期望起点只按倍率推进；相似片段只做局部对齐，不能累积偏移，
	// 否则慢速播放会被搜索窗口一步一步带快。
	d.pos = expected + int64(math.Round(float64(d.hop)*d.speed))
	d.trim()

	// 输入读完且无法再凑出下一个窗口时，把重叠区剩下的半窗补出去。
	if d.inEOF && d.pos+int64(d.win) > d.base+d.framesInBuf() {
		d.flushTail()
		return false
	}
	if d.err != nil {
		d.flushTail()
		return false
	}
	return true
}

// flushTail 输出最后一个窗留下的重叠部分，只做一次。
func (d *speedDecoder) flushTail() {
	if d.ended {
		return
	}
	d.pending = append(d.pending, d.acc[:d.hop*d.channels]...)
	clear(d.acc)
	d.ended = true
}

func (d *speedDecoder) pendingFrames() int64 { return int64(len(d.pending) / d.channels) }

func (d *speedDecoder) Read(out []float32) (int, error) {
	want := int64(len(out) / d.channels)
	if want == 0 {
		return 0, nil
	}
	// 不能超过 Len，否则播放器会把多出来的尾音算进时长。
	if limit := d.Len(); limit >= 0 {
		if d.read >= limit {
			if d.err != nil {
				return 0, d.err
			}
			return 0, io.EOF
		}
		want = min(want, limit-d.read)
	}
	for d.pendingFrames() < want && !d.ended {
		if !d.step() {
			break
		}
	}
	n := min(want, d.pendingFrames())
	copy(out, d.pending[:n*int64(d.channels)])
	d.pending = d.pending[n*int64(d.channels):]
	d.read += n
	if n == 0 {
		if d.err != nil {
			return 0, d.err
		}
		if d.ended || d.inEOF {
			return 0, io.EOF
		}
		return 0, io.ErrNoProgress
	}
	return int(n) * d.channels, nil
}
