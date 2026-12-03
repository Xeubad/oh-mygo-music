package app

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	neturl "net/url"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// 更新镜像：GitHub 直连之外再挂多路代理，参考 myMusic 的多源更新。
// 只改变"从哪里取字节"，清单里的 Ed25519 签名仍由 mygo.Updater 用构建时的公钥校验，
// 镜像改过内容会被拒绝安装，所以多挂几路不降低安全性。
var updateMirrorPrefixes = []string{
	"https://gh-proxy.com/",
	"https://gh-proxy.org/",
	"https://ghfast.top/",
	"https://ghfile.geekertao.top/",
	"https://gh.3w.pm/",
	"https://cors.isteed.cc/",
	"https://ghproxy.net/",
}

// updateProbeTimeout 是测速的总时限：某一路半天不回就按不可用处理，
// 不能让更新检查被最慢的镜像拖住。
const updateProbeTimeout = 5 * time.Second

// updateHTTP 只对"连得上、给得出响应头"设时限：安装包慢慢下不打断，
// 而某一路半天不给响应头就换下一路。整体超时交给调用方的 ctx。
var updateHTTP = &http.Client{Transport: &http.Transport{
	DialContext:           (&net.Dialer{Timeout: 6 * time.Second}).DialContext,
	TLSHandshakeTimeout:   8 * time.Second,
	ResponseHeaderTimeout: 8 * time.Second,
	ForceAttemptHTTP2:     true,
}}

// mirrorSource 是 mygo.Updater 的更新源：从 GitHub Releases 取本平台的清单，
// 再按清单里的地址取安装包，每一步都并发测速后逐路重试。
type mirrorSource struct {
	repo string // owner/name，来自 release.json
	base string // 测试用；空表示 https://github.com
}

func (m mirrorSource) baseURL() string {
	if m.base != "" {
		return strings.TrimSuffix(m.base, "/")
	}
	return "https://github.com"
}

// Manifest 取当前平台的最新正式版清单。latest/download 会稳定指向最新
// 正式版的同名资产，省掉一次 GitHub API 请求，也让所有镜像都能直接代理。
func (m mirrorSource) Manifest(ctx context.Context, _ bool) (io.ReadCloser, error) {
	name := "update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json"
	return m.get(ctx, m.baseURL()+"/"+m.repo+"/releases/latest/download/"+name)
}

// Open 取清单里点名的安装包或增量包，同样逐路重试。清单可能经过镜像，
// 只接受 GitHub 资产地址，避免被篡改的清单把请求引向本机或内网。
func (m mirrorSource) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	if !isReleaseAssetURL(url) {
		return nil, fmt.Errorf("refusing update file %q", url)
	}
	return m.get(ctx, url)
}

func isReleaseAssetURL(raw string) bool {
	u, err := neturl.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || host == "objects.githubusercontent.com"
}

// get 并发测速直连和各路镜像，按速度从快到慢逐个尝试，返回第一个成功的响应体。
func (m mirrorSource) get(ctx context.Context, url string) (io.ReadCloser, error) {
	candidates := orderBySpeed(ctx, append([]string{url}, mirrorURLs(url)...))
	var lastErr error
	for _, candidate := range candidates {
		body, err := m.try(ctx, candidate)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no mirror could fetch %s", url)
	}
	return nil, lastErr
}

func (m mirrorSource) try(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// GitHub 不带 User-Agent 会被拒，镜像也沿用同一套规则。
	req.Header.Set("User-Agent", "oh-mygo-music-updater")
	resp, err := updateHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return resp.Body, nil
}

// orderBySpeed 并发 HEAD 探测各线路，按响应快慢排序。探测失败的线路
// 保留在末尾按原顺序兜底：有的服务器不支持 HEAD，不能据此判定不可用。
func orderBySpeed(ctx context.Context, urls []string) []string {
	if len(urls) < 2 {
		return urls
	}
	type probe struct {
		index int
		ok    bool
		took  time.Duration
	}
	results := make([]probe, len(urls))
	probeCtx, cancel := context.WithTimeout(ctx, updateProbeTimeout)
	defer cancel()
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(i int, u string) {
			defer wg.Done()
			results[i] = probe{index: i}
			req, err := http.NewRequestWithContext(probeCtx, http.MethodHead, u, nil)
			if err != nil {
				return
			}
			req.Header.Set("User-Agent", "oh-mygo-music-updater")
			started := time.Now()
			resp, err := updateHTTP.Do(req)
			if err != nil {
				return
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusMethodNotAllowed {
				return
			}
			results[i] = probe{index: i, ok: true, took: time.Since(started)}
		}(i, u)
	}
	wg.Wait()
	sort.SliceStable(results, func(a, b int) bool {
		ra, rb := results[a], results[b]
		if ra.ok != rb.ok {
			return ra.ok
		}
		if ra.ok && ra.took != rb.took {
			return ra.took < rb.took
		}
		return ra.index < rb.index
	})
	out := make([]string, len(urls))
	for i, r := range results {
		out[i] = urls[r.index]
	}
	return out
}

// mirrorURLs 把原始地址挂到各路镜像后面。代理是前缀式的：
// https://gh-proxy.com/https://github.com/...
func mirrorURLs(url string) []string {
	out := make([]string, 0, len(updateMirrorPrefixes))
	if !strings.HasPrefix(url, "https://") {
		return out
	}
	for _, prefix := range updateMirrorPrefixes {
		out = append(out, prefix+url)
	}
	return out
}
