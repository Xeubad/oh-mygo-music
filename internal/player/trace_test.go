package player

import (
	"slices"
	"testing"
)

// 详情要按顺序说明这次播放从哪里拿到音频：先看缓存有没有，再问插件，最后解码。
func TestPlaybackTraceRecordsFetchSteps(t *testing.T) {
	p, ch, q := pickyQueue()
	defer p.stop()
	p.PlayTrack(q, 0)
	settle(t, ch, p)
	want := []TraceStep{
		{Kind: TraceCache, Result: "miss"},
		{Kind: TraceSource, Result: "ok"},
		{Kind: TraceDecode, Result: "ok"},
	}
	if got := p.PlaybackTrace(); !slices.Equal(got, want) {
		t.Fatalf("trace %+v, want %+v", got, want)
	}
}

// 插件说不能播放时，步骤里要留下失败分类；切到下一首后旧记录不能跟过来。
func TestPlaybackTraceStaysWithItsTrack(t *testing.T) {
	p, ch, q := pickyQueue()
	defer p.stop()
	p.PlayTrack(q, 1)
	settle(t, ch, p)
	steps := p.PlaybackTrace()
	if len(steps) != 2 || steps[0].Kind != TraceCache || steps[1].Kind != TraceSource ||
		steps[1].Result != "failed" || steps[1].Reason != "unavailable" {
		t.Fatalf("trace %+v", steps)
	}
	p.Jump(0)
	settle(t, ch, p)
	steps = p.PlaybackTrace()
	if len(steps) != 3 || steps[0].Kind != TraceCache || steps[1].Result != "ok" {
		t.Fatalf("trace of the next track: %+v", steps)
	}
}
