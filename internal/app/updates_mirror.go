package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// 更新镜像：GitHub 直连之外再挂两路代理。只改变"从哪里取字节"，
// 清单里的 Ed25519 签名仍由 mygo.Updater 用构建时的公钥校验，
// 镜像改过内容会被拒绝安装，所以多挂几路不降低安全性。
// 顺序是先直连、再代理：直连能通时它最快，也不依赖第三方。
var updateMirrorPrefixes = []string{
	"https://gh-proxy.com/",
	"https://gh-proxy.org/",
}

// updateHTTP 只对"连得上、给得出响应头"设时限：安装包慢慢下不打断，
// 而某一路半天不给响应头就换下一路。整体超时交给调用方的 ctx。
var updateHTTP = &http.Client{Transport: &http.Transport{
	DialContext:           (&net.Dialer{Timeout: 6 * time.Second}).DialContext,
	TLSHandshakeTimeout:   8 * time.Second,
	ResponseHeaderTimeout: 8 * time.Second,
	ForceAttemptHTTP2:     true,
}}

// mirrorSource 是 mygo.Updater 的更新源：从 GitHub Releases 取本平台的清单，
// 再按清单里的地址取安装包，每一步失败都换下一路镜像重试。
type mirrorSource struct {
	repo string // owner/name，来自 release.json
	api  string // 测试用；空表示 GitHub 公开 API
}

func (m mirrorSource) apiBase() string {
	if m.api != "" {
		return strings.TrimSuffix(m.api, "/")
	}
	return "https://api.github.com"
}

// Manifest 取当前平台的最新正式版清单。预发布通道这里不细分：
// 本仓库只发正式版，GitHub 的 latest 也不会是预发布。
func (m mirrorSource) Manifest(ctx context.Context, _ bool) (io.ReadCloser, error) {
	body, err := m.get(ctx, m.apiBase()+"/repos/"+m.repo+"/releases/latest")
	if err != nil {
		return nil, err
	}
	defer body.Close()
	var release struct {
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	// 清单本身不含安装包，几十 KB；这里给一个上限，避免异常响应把内存吃满。
	if err := json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(&release); err != nil {
		return nil, fmt.Errorf("reading the latest release: %w", err)
	}
	want := "update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json"
	for _, asset := range release.Assets {
		if asset.Name == want {
			return m.get(ctx, asset.URL)
		}
	}
	return nil, fmt.Errorf("the latest release has no %s", want)
}

// Open 取清单里点名的安装包或增量包，同样逐路重试。
func (m mirrorSource) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	return m.get(ctx, url)
}

// get 依次尝试直连和各路镜像，返回第一个成功的响应体。
func (m mirrorSource) get(ctx context.Context, url string) (io.ReadCloser, error) {
	var lastErr error
	for _, candidate := range append([]string{url}, mirrorURLs(url)...) {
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
	// GitHub 的 API 不带 User-Agent 会被拒，镜像也沿用同一套规则。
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
