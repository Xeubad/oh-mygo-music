package plugin

import (
	"context"
	"errors"
	"time"

	"mygo-music/internal/music"
	"mygo-music/internal/mv"
)

// MVSource 把一个导出 mvSearch 与 mvResolve 的插件当作 MV 源。
//
// 插件的 ID 就是源 ID：与内置源同名时优先，这样装了插件就不必再跑 API 服务。
// 搜索和取流都走插件自己的网络权限，宿主不转交登录态。
type MVSource struct{ p *Plugin }

// NewMVSource 包装一个插件；只有两个导出都有时调用方才该创建。
func NewMVSource(p *Plugin) *MVSource { return &MVSource{p: p} }

// ID 优先用 plugin.json 的 mvSource：独立 MV 插件可能与音乐源插件不同 ID，
// 但绑定和设置里仍认同一个源。
func (s *MVSource) ID() mv.SourceID {
	if id := s.p.manifest.MVSource; id != "" {
		return mv.SourceID(id)
	}
	return mv.SourceID(s.p.manifest.ID)
}

// Label 用插件名，随语言变化。
func (s *MVSource) Label() string { return s.p.Info().Name }

// mvCandidate 是插件答的一条搜索结果；时长用毫秒，和 music.Track 一致。
type mvCandidate struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Uploader  string `json:"uploader"`
	Duration  int64  `json:"duration"`
	Thumbnail string `json:"thumbnail"`
}

func (s *MVSource) Search(ctx context.Context, query string) ([]mv.Candidate, error) {
	var found []mvCandidate
	if err := s.p.callContext(ctx, "mvSearch", map[string]string{"query": query}, &found); err != nil {
		return nil, mvError(err)
	}
	out := make([]mv.Candidate, 0, len(found))
	for _, c := range found {
		out = append(out, mv.Candidate{
			Source:    s.ID(),
			VideoID:   c.ID,
			Title:     c.Title,
			Uploader:  c.Uploader,
			Duration:  time.Duration(c.Duration) * time.Millisecond,
			Thumbnail: c.Thumbnail,
		})
	}
	return out, nil
}

// mvResolved 是插件答的一条可播放流；没有有效期时按 mv 的保守值处理。
type mvResolved struct {
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt time.Time         `json:"expiresAt,omitempty"`
}

func (s *MVSource) Resolve(ctx context.Context, videoID string) (*mv.Resolved, error) {
	var got mvResolved
	if err := s.p.callContext(ctx, "mvResolve", map[string]string{"id": videoID}, &got); err != nil {
		return nil, mvError(err)
	}
	if got.URL == "" {
		return nil, mv.ErrNoCompatibleStream
	}
	return &mv.Resolved{URL: got.URL, Headers: got.Headers, ExpiresAt: got.ExpiresAt}, nil
}

// PageURL 让插件给出来源页面；没导出时没有可打开的地址。
// 只在菜单点击时调用，超时要短，别卡住主线程。
func (s *MVSource) PageURL(videoID string) string {
	var page string
	if err := s.p.callWithin(3*time.Second, "mvPageURL", map[string]string{"id": videoID}, &page); err != nil {
		return ""
	}
	return page
}

// mvError 把插件的通用错误码换成 MV 层能识别的：登录失效不换源，
// 其余不可用的源交给回退逻辑。
func mvError(err error) error {
	switch {
	case errors.Is(err, music.ErrSignIn):
		return mv.ErrUnauthorized
	case errors.Is(err, music.ErrUnsupported):
		return mv.ErrNoCompatibleStream
	}
	return err
}
