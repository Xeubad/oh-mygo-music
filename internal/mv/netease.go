package mv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// 网易云源不内嵌 API 服务：它通过 NeteaseCloudMusicApiEnhanced 暴露的本机 HTTP
// 端点工作，服务没启动、超时或返回异常都只算这个源失败，由上层换源。
const (
	defaultNeteaseAPI = "http://127.0.0.1:3000"
	// EnvNeteaseAPI 覆盖服务地址，方便服务跑在别的端口或局域网机器上。
	EnvNeteaseAPI = "MYGO_NETEASE_API"
)

// ErrTrialOnly 表示只拿到试看片段。首版不把试看当可播放，交给上层换源。
var ErrTrialOnly = errors.New("mv: only a trial clip is available")

// Netease 是网易云 MV 源。Cookie 首版留空：免登录路径已能搜索和取流，
// 登录增强等真实服务实测后再接。
type Netease struct {
	BaseURL string
	HTTP    Doer
	Cookie  string
	Quality QualityOptions
}

// NeteaseAPIBase 返回当前配置的服务地址，默认本机 3000 端口。
func NeteaseAPIBase() string {
	if value := strings.TrimSpace(os.Getenv(EnvNeteaseAPI)); value != "" {
		return strings.TrimRight(value, "/")
	}
	return defaultNeteaseAPI
}

// NewNetease 构造网易云源；baseURL 为空时读环境变量或默认值。
func NewNetease(baseURL, cookie string, quality QualityOptions) *Netease {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = NeteaseAPIBase()
	}
	return &Netease{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 20 * time.Second},
		Cookie:  cookie,
		Quality: quality,
	}
}

func (n *Netease) ID() SourceID { return SourceNetease }

func (n *Netease) Label() string { return "NetEase Cloud Music" }

func (n *Netease) PageURL(videoID string) string {
	return "https://music.163.com/mv?id=" + url.QueryEscape(videoID)
}

// get 调本机服务并解出 JSON。服务返回的 code 不是 200/0 时按失败处理。
func (n *Netease) get(ctx context.Context, path string, params url.Values) (map[string]any, error) {
	endpoint := n.BaseURL + path
	if len(params) > 0 {
		endpoint += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	// Cookie 走请求头而不是 URL，避免登录态被写进日志或诊断信息。
	if n.Cookie != "" {
		req.Header.Set("Cookie", n.Cookie)
	}
	client := n.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("netease %s: HTTP %d", path, resp.StatusCode)
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("netease %s: response is not JSON", path)
	}
	if code, ok := number(payload["code"]); ok && code != 0 && code != 200 {
		// 301 需要登录：这和网络失败不同，换源解决不了。
		if code == 301 || code == 401 {
			return nil, ErrUnauthorized
		}
		return nil, fmt.Errorf("netease %s: code %d", path, int(code))
	}
	return payload, nil
}

// Search 按关键词查 MV，字段映射见 docs/online-mv/SOURCE.md。
func (n *Netease) Search(ctx context.Context, query string) ([]Candidate, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("mv: empty search query")
	}
	params := url.Values{
		"keywords": {query},
		"type":     {"1004"}, // 1004 = MV
		"limit":    {"30"},
		"offset":   {"0"},
	}
	payload, err := n.get(ctx, "/cloudsearch", params)
	if err != nil {
		return nil, err
	}
	result, _ := payload["result"].(map[string]any)
	items, _ := result["mvs"].([]any)
	out := make([]Candidate, 0, len(items))
	for _, item := range items {
		record, _ := item.(map[string]any)
		id := idString(record["id"])
		if id == "" {
			continue
		}
		uploader, _ := record["artistName"].(string)
		if strings.TrimSpace(uploader) == "" {
			uploader = neteaseArtists(record["artists"])
		}
		cover, _ := record["cover"].(string)
		out = append(out, Candidate{
			Source:    SourceNetease,
			VideoID:   id,
			Title:     firstString(record["name"]),
			Uploader:  uploader,
			Duration:  time.Duration(numberOr(record["duration"])) * time.Millisecond,
			Thumbnail: cover,
		})
	}
	return out, nil
}

// Resolve 取直链。只拿到试看片段时返回 ErrTrialOnly，让上层换源而不是播半截。
func (n *Netease) Resolve(ctx context.Context, videoID string) (*Resolved, error) {
	videoID = strings.TrimSpace(videoID)
	if videoID == "" {
		return nil, errors.New("mv: empty video id")
	}
	params := url.Values{
		"id": {videoID},
		"r":  {strconv.Itoa(n.Quality.Limit())},
	}
	payload, err := n.get(ctx, "/mv/url", params)
	if err != nil {
		return nil, err
	}
	data, _ := payload["data"].(map[string]any)
	if data == nil {
		return nil, errors.New("mv: netease mv/url has no data")
	}
	if trial := data["freeTrialInfo"]; trial != nil {
		return nil, ErrTrialOnly
	}
	address := firstString(data["url"])
	if address == "" {
		return nil, errors.New("mv: netease mv has no playable url")
	}
	// expi 的单位在真实响应里还没核对，先按保守有效期缓存，交给代理到期重取。
	return &Resolved{
		StreamInfo: StreamInfo{Kind: "netease"},
		URL:        address,
		ExpiresAt:  time.Now().Add(resolveTTL),
	}, nil
}

// neteaseArtists 在 artistName 缺失时从 artists 列表拼出展示名。
func neteaseArtists(value any) string {
	items, _ := value.([]any)
	names := make([]string, 0, len(items))
	for _, item := range items {
		record, _ := item.(map[string]any)
		name, _ := record["name"].(string)
		if strings.TrimSpace(name) == "" {
			name, _ = record["artistName"].(string)
		}
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, " / ")
}

// idString 兼容数字和字符串两种 ID 形态。
func idString(value any) string {
	switch v := value.(type) {
	case float64:
		if v <= 0 {
			return ""
		}
		return strconv.FormatInt(int64(v), 10)
	case string:
		return strings.TrimSpace(v)
	}
	return ""
}
