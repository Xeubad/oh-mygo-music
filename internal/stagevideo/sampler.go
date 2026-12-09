// Package stagevideo turns the stage WebView's live frames into a video file.
package stagevideo

import (
	"context"
	"errors"
	"time"
)

// ErrNoFrames 表示 screencast 一直没有送来第一帧。
var ErrNoFrames = errors.New("stagevideo: no frames arrived")

// Frame 是 screencast 送来的一帧 JPEG。
type Frame struct {
	Data []byte
	At   time.Duration // 收到时对应的导出时间，只用于诊断
}

// Sampler 把来到速度不稳定的 screencast 帧切成严格固定帧率的输出序列。
//
// 导出时钟由 Go 推进，画面帧可能比输出帧快（screencast 约 100fps）也可能慢；
// 采样器只保留最新一帧，到点没有新帧就重复上一帧，保证每帧都对应
// 时间轴上确定的位置，音画不会因为抓帧抖动而漂移。
type Sampler struct {
	fps      int
	total    int
	write    func([]byte) error
	Progress func(done, total int) // 每写出一帧回调，调用方自己节流
	in       chan Frame
	firstIn  time.Duration // 第一帧的最长等待，测试可缩短
}

// NewSampler 按 fps 和歌曲时长准备输出；write 按顺序收到每一帧 JPEG。
func NewSampler(fps int, duration time.Duration, write func([]byte) error) *Sampler {
	if fps <= 0 {
		fps = 30
	}
	// 用整数向上取整，避免 1/30 秒截断把 2 秒算成 61 帧。
	total := int((duration*time.Duration(fps) + time.Second - 1) / time.Second)
	if total < 0 {
		total = 0
	}
	return &Sampler{
		fps:     fps,
		total:   total,
		write:   write,
		in:      make(chan Frame, 4),
		firstIn: 30 * time.Second,
	}
}

// Push 交给采样器一帧；始终不阻塞，调用方是 WebView 的 UI 线程。
// 队列满时丢掉最旧的一帧，刚画出来的画面比旧帧更有用。
func (s *Sampler) Push(data []byte, at time.Duration) {
	if len(data) == 0 {
		return
	}
	frame := Frame{Data: data, At: at}
	select {
	case s.in <- frame:
		return
	default:
	}
	select {
	case <-s.in:
	default:
	}
	select {
	case s.in <- frame:
	default:
	}
}

// Run 按固定帧率写完整首歌，返回写入帧数。
func (s *Sampler) Run(ctx context.Context) (int, error) {
	if s.total == 0 {
		return 0, nil
	}
	var current Frame
	select {
	case current = <-s.in:
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-time.After(s.firstIn):
		return 0, ErrNoFrames
	}

	tick := time.NewTicker(time.Second / time.Duration(s.fps))
	defer tick.Stop()
	written := 0
	for written < s.total {
		// 到下一个输出时刻之前，持续吸收新帧，只保留最后一张。
	wait:
		for {
			select {
			case frame := <-s.in:
				current = frame
			case <-tick.C:
				break wait
			case <-ctx.Done():
				return written, ctx.Err()
			}
		}
		if err := s.write(current.Data); err != nil {
			return written, err
		}
		written++
		if s.Progress != nil {
			s.Progress(written, s.total)
		}
	}
	return written, nil
}

// Total 是这首歌按当前帧率应有的输出帧数。
func (s *Sampler) Total() int { return s.total }
