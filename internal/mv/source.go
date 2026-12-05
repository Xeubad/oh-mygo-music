package mv

import "context"

// SourceID 是 MV 源在绑定与缓存里的稳定标识。
// 展示名可以改，这个不能改，否则旧绑定会认不出自己属于哪个源。
type SourceID string

const (
	SourceBilibili SourceID = "bilibili"
	SourceNetease  SourceID = "netease"
)

// Source 是一个 MV 源：按关键词搜候选，也把一条候选解析成可播放流。
// 不同源的视频 ID 可能相同，调用方存候选时必须同时带上 ID()。
type Source interface {
	ID() SourceID
	Label() string
	Search(ctx context.Context, query string) ([]Candidate, error)
	Resolve(ctx context.Context, videoID string) (*Resolved, error)
	// PageURL 是这条 MV 在原站的页面，供「打开来源」使用。
	PageURL(videoID string) string
}

// Bilibili 是 B 站源，内部复用原有的 Client。
type Bilibili struct{ *Client }

// NewBilibili 按当前登录凭据与画质偏好构造 B 站源。
func NewBilibili(cookie string, quality QualityOptions) *Bilibili {
	client := NewClient()
	client.Cookie, client.Quality = cookie, quality
	return &Bilibili{Client: client}
}

func (b *Bilibili) ID() SourceID { return SourceBilibili }

func (b *Bilibili) Label() string { return SourceLabel(b.ID()) }

// SourceLabel 是源在界面上的展示名；品牌名保持原文，中文由 i18n 覆盖。
func SourceLabel(id SourceID) string {
	switch normalizeSource(id) {
	case SourceNetease:
		return "NetEase Cloud Music"
	default:
		return "Bilibili"
	}
}

// Search 在原始结果上补源标识，界面据此把候选按源分组。
func (b *Bilibili) Search(ctx context.Context, query string) ([]Candidate, error) {
	found, err := b.Client.Search(ctx, query)
	for i := range found {
		found[i].Source = SourceBilibili
	}
	return found, err
}

func (b *Bilibili) PageURL(videoID string) string {
	return "https://www.bilibili.com/video/" + videoID
}
