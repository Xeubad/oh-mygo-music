package player

import (
	"io"
	"testing"
	"time"
)

// 两首节奏接近时取整拍长度，相差过大时只跟 A；置信度不足不采用。
func TestBeatCrossfadeWholeBeats(t *testing.T) {
	duration, ok := BeatCrossfade(120, 122, .9, .9)
	if !ok || duration < 3900*time.Millisecond || duration > 4100*time.Millisecond {
		t.Fatalf("120/122 BPM 得到 %v %v", duration, ok)
	}
	duration, ok = BeatCrossfade(120, 90, .9, .9)
	if !ok || duration < 3900*time.Millisecond || duration > 4100*time.Millisecond {
		t.Fatalf("节奏不同时应只跟 A: %v %v", duration, ok)
	}
	if _, ok := BeatCrossfade(120, 120, .3, .9); ok {
		t.Fatal("置信度不足仍启用了自动混音")
	}
	if _, ok := BeatCrossfade(0, 120, .9, .9); ok {
		t.Fatal("缺少 A 的节奏仍启用了自动混音")
	}
}

// 预解码缓冲要独立分析下一首的节拍，不能依赖舞台的“按速度”开关。
func TestTransitionBufferAnalyzesTempoOnItsOwn(t *testing.T) {
	const rate = 48000
	const seconds = 6
	samples := make([]float32, rate*seconds*2)
	// 120 BPM：每 0.5 秒一个 10ms 脉冲，其余静音。
	for beat := 0; beat*rate/2 < rate*seconds; beat++ {
		start := beat * rate / 2
		for frame := start; frame < start+rate/100 && frame < rate*seconds; frame++ {
			samples[frame*2], samples[frame*2+1] = 3, 3
		}
	}
	buffer := newTransitionBuffer(&transitionSamples{samples: samples, rate: rate})
	buffer.setTempoEnabled(true)
	defer buffer.Close()
	buffer.ready()
	dst := make([]float32, 4096)
	for {
		if _, err := buffer.Read(dst); err != nil {
			if err != io.EOF {
				t.Fatalf("读取预解码缓冲: %v", err)
			}
			break
		}
	}
	deadline := time.Now().Add(time.Second)
	for {
		bpm, confidence := buffer.tempoLatest()
		if bpm > 0 {
			if bpm < 117 || bpm > 123 {
				t.Fatalf("节拍识别为 %.1f BPM", bpm)
			}
			if confidence < .5 {
				t.Fatalf("节拍置信度 %.2f", confidence)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("预解码缓冲没有产出节拍")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// 自动混音把预分析出的节拍用进真实淡化长度；没有分析结果时保留用户设置。
func TestAutomixDurationUsesBufferTempo(t *testing.T) {
	beats := func() []float32 {
		const rate = 48000
		samples := make([]float32, rate*6*2)
		for beat := 0; beat*rate/2 < rate*6; beat++ {
			start := beat * rate / 2
			for frame := start; frame < start+rate/100 && frame < rate*6; frame++ {
				samples[frame*2], samples[frame*2+1] = 3, 3
			}
		}
		return samples
	}
	outgoing := newTransitionBuffer(&transitionSamples{samples: beats(), rate: 48000})
	incoming := newTransitionBuffer(&transitionSamples{samples: beats(), rate: 48000})
	defer outgoing.Close()
	defer incoming.Close()
	outgoing.setTempoEnabled(true)
	incoming.setTempoEnabled(true)
	outgoing.tempo.feed(0, beats(), 48000)
	incoming.tempo.feed(0, beats(), 48000)

	output := newTransitionOutput(outgoing)
	output.next = &transitionVoice{decoder: incoming, length: incoming.Len(), id: 7}
	output.voices[7] = output.next
	output.current.pos = 264000
	duration := output.automixDuration(output.current, 5*48000)
	if duration < 48000*39/10 || duration > 48000*41/10 {
		t.Fatalf("自动混音时长 %.2fs", float64(duration)/48000)
	}

	// 分析不可用时退回调用方传入的用户时长。
	output.current.decoder = &transitionSamples{samples: []float32{.2, .2}, rate: 48000}
	output.autoID, output.autoFrames, output.autoChecked = 0, 0, -1
	if fallback := output.automixDuration(output.current, 5*48000); fallback != 5*48000 {
		t.Fatalf("没有节拍时用了 %d 帧", fallback)
	}
}

// 进度条读取淡化进度：overlap 是输出帧数，不能按秒换算。
func TestTransitionMixingReportsProgress(t *testing.T) {
	output := newTransitionOutput(&transitionSamples{samples: []float32{.1, .1}, rate: 48000})
	defer output.Close()
	output.mu.Lock()
	output.tail = output.current
	output.overlap, output.progress = 4*48000, 48000
	output.mu.Unlock()
	progress, remaining, ok := output.mixing()
	if !ok || progress != .25 || remaining != 3*time.Second {
		t.Fatalf("进度 %.2f 剩余 %v ok=%v", progress, remaining, ok)
	}
}

// 关闭自动混音时不分析，避免没开的用户白付解码开销。
func TestTransitionBufferKeepsTempoOffByDefault(t *testing.T) {
	buffer := newTransitionBuffer(&transitionSamples{samples: []float32{.2, .2}, rate: 48000})
	defer buffer.Close()
	// 尚未启动 worker，这里读开关不会与音频线程竞争。
	if buffer.tempo.enabled {
		t.Fatal("默认启用了节拍分析")
	}
}
