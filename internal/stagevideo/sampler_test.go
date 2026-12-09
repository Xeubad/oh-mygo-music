package stagevideo

import (
	"context"
	"errors"
	"testing"
	"time"
)

// 采样器必须把有限的输入帧补成固定数量的输出帧，否则视频会比音频短。
func TestSamplerRepeatsLastFrame(t *testing.T) {
	var got []string
	s := NewSampler(100, 50*time.Millisecond, func(data []byte) error {
		got = append(got, string(data))
		return nil
	})
	s.Push([]byte("a"), 0)
	progress := 0
	s.Progress = func(done, total int) { progress++ }
	n, err := s.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 5 || len(got) != 5 {
		t.Fatalf("wrote %d frames (%d), want 5", n, len(got))
	}
	if progress != 5 {
		t.Fatalf("progress ran %d times, want 5", progress)
	}
	for i, frame := range got {
		if frame != "a" {
			t.Fatalf("frame %d = %q, want the last frame repeated", i, frame)
		}
	}
}

// 采样器要追最新画面：首帧之后到达的帧不能等下一个输出点才用上。
func TestSamplerUsesLatestFrame(t *testing.T) {
	var got []string
	s := NewSampler(100, 50*time.Millisecond, func(data []byte) error {
		got = append(got, string(data))
		return nil
	})
	s.Push([]byte("first"), 0)
	s.Push([]byte("latest"), 0)
	if _, err := s.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0] != "latest" {
		t.Fatalf("frames start with %q, want latest", got)
	}
}

// 取消录制后要尽快返回，并把已经写出的帧数交回去，方便清理。
func TestSamplerCancels(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	s := NewSampler(100, time.Second, func([]byte) error { return nil })
	s.Push([]byte("a"), 0)
	done := make(chan error, 1)
	go func() {
		_, err := s.Run(ctx)
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run returned %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after cancel")
	}
}

// 一直没有画面时要报错，而不是写出一段没有内容的视频。
func TestSamplerNoFrames(t *testing.T) {
	s := NewSampler(100, time.Second, func([]byte) error { return nil })
	s.firstIn = 10 * time.Millisecond
	if _, err := s.Run(context.Background()); !errors.Is(err, ErrNoFrames) {
		t.Fatalf("Run returned %v, want ErrNoFrames", err)
	}
}

// 队列满时丢旧帧；最新的画面不能因为 UI 线程推得快就被丢掉。
func TestSamplerPushKeepsNewest(t *testing.T) {
	s := NewSampler(100, time.Second, func([]byte) error { return nil })
	for i := 0; i < 20; i++ {
		s.Push([]byte{byte(i)}, 0)
	}
	// 队列里最后几帧一定是最近推入的。
	last := <-s.in
	for {
		select {
		case f := <-s.in:
			last = f
		default:
			if string(last.Data) != string([]byte{19}) {
				t.Fatalf("kept %v, want the newest frame", last.Data)
			}
			return
		}
	}
}
