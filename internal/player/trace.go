package player

import (
	"context"
	"errors"
	"slices"

	"mygo-music/internal/music"
)

// TraceStep 是一次取流尝试的可公开摘要：只有阶段与结果，不含 URL、请求头、
// 令牌或插件原始错误文本，界面可安全地按顺序展示。
type TraceStep struct {
	Kind   string // prefetch, cache, source 或 decode
	Result string // ok, miss 或 failed
	Reason string // 失败分类，与 PlaybackFeedback.Failure 一致
}

// 取流步骤的阶段名。
const (
	TracePrefetch = "prefetch"
	TraceCache    = "cache"
	TraceSource   = "source"
	TraceDecode   = "decode"
)

// failureCategory 把错误归入界面认识的分类；原始错误从不外传。
func failureCategory(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, music.ErrSignIn):
		return "sign-in"
	case errors.Is(err, music.ErrSetup):
		return "setup"
	case errors.Is(err, errNoSource):
		return "source-unavailable"
	case errors.Is(err, music.ErrUnavailable):
		return "unavailable"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "failed"
	}
}

// resetTrace 为新一代播放清空上一步的取流记录。
func (p *Player) resetTrace(gen int) {
	p.liveMu.Lock()
	p.traceGen, p.trace = gen, nil
	p.liveMu.Unlock()
}

// noteTrace 只接受当前代的步骤，快切歌曲后迟到的结果不会写进新曲详情。
func (p *Player) noteTrace(gen int, step TraceStep) {
	p.liveMu.Lock()
	if p.traceGen == gen {
		p.trace = append(p.trace, step)
	}
	p.liveMu.Unlock()
}

// PlaybackTrace 返回当前播放实例已采集的取流步骤快照。
func (p *Player) PlaybackTrace() []TraceStep {
	p.liveMu.Lock()
	defer p.liveMu.Unlock()
	return slices.Clone(p.trace)
}
