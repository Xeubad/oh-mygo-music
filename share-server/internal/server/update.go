package server

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	updateStatusFile  = "status.json"
	updateRequestDir  = "request"
	updateRequestFile = "request.json"
	updateReadyFile   = "updater-ready"
	updateActiveTTL   = 30 * time.Minute
)

var shareTagsURL = "https://api.github.com/repos/Xeubad/oh-mygo-music/git/matching-refs/tags/share-server-v"

//go:embed web/update.css
var updatePageCSS string

//go:embed web/update.js
var updatePageJS string

// UpdateStatus is returned by GET /api/update/status and POST /api/update.
type UpdateStatus struct {
	Version         string `json:"version"`
	LatestVersion   string `json:"latestVersion,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	UpdaterEnabled  bool   `json:"updaterEnabled"`
	State           string `json:"state"`
	RequestID       string `json:"requestId,omitempty"`
	FromVersion     string `json:"fromVersion,omitempty"`
	ToVersion       string `json:"toVersion,omitempty"`
	Message         string `json:"message,omitempty"`
	UpdatedAt       string `json:"updatedAt,omitempty"`
	LatestError     string `json:"latestError,omitempty"`
}

type updateRequest struct {
	RequestID     string `json:"requestId"`
	TargetVersion string `json:"targetVersion"`
	RequestedAt   string `json:"requestedAt"`
}

type updateHostStatus struct {
	State       string `json:"state"`
	RequestID   string `json:"requestId,omitempty"`
	FromVersion string `json:"fromVersion,omitempty"`
	ToVersion   string `json:"toVersion,omitempty"`
	Message     string `json:"message,omitempty"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

type updatePage struct {
	Nonce          string
	Version        string
	UpdaterEnabled bool
	Style          template.CSS
	Script         template.JS
}

var shareVersionPattern = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)$`)

var updatePageTemplate = template.Must(template.New("update").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="robots" content="noindex,nofollow">
<meta name="description" content="Oh MyGo Share 分享服务器更新控制台">
<link rel="icon" href="data:image/svg+xml,%3csvg%20xmlns='http://www.w3.org/2000/svg'%20width='128'%20height='128'%20viewBox='0%200%20128%20128'%3e%3ccircle%20cx='64'%20cy='64'%20r='56'%20fill='none'%20stroke='%23fff'%20stroke-width='8'/%3e%3ccircle%20cx='64'%20cy='64'%20r='16'%20fill='%23fff'/%3e%3ccircle%20cx='64'%20cy='64'%20r='4'%20fill='%23000'/%3e%3c/svg%3e">
<title>服务更新 · Oh MyGo Share</title>
<style nonce="{{.Nonce}}">{{.Style}}</style>
</head>
<body>
<div class="backdrop" aria-hidden="true"></div>
<main class="update-shell">
  <header class="update-head">
    <div class="brand">
      <div class="brand-mark" aria-hidden="true"></div>
      <div class="brand-copy">
        <strong>Oh MyGo Share</strong>
        <span>服务更新控制台</span>
      </div>
    </div>
    <div class="version-pill">当前版本 <code id="current-version">{{.Version}}</code></div>
  </header>

  <section class="update-card">
    <h1>更新分享服务器</h1>
    <p class="lede">输入部署时配置的 <code>SHARE_TOKEN</code> 管理令牌，检查新版本并重建容器。</p>
    {{if not .UpdaterEnabled}}
    <div class="notice notice-warn" id="updater-disabled">未检测到宿主机自动更新器（systemd）。请在服务器上重新运行 curl 安装脚本以安装更新器。</div>
    {{end}}

    <form id="auth-form" class="auth-form" autocomplete="off" novalidate>
      <label for="token-input">管理令牌 SHARE_TOKEN</label>
      <div class="token-row">
        <input id="token-input" type="password" name="token" placeholder="粘贴 SHARE_TOKEN" autocomplete="off" spellcheck="false" required>
        <button type="submit" id="auth-submit" class="btn btn-primary">验证令牌</button>
      </div>
      <p class="error" id="auth-error" role="alert" hidden></p>
      <p class="hint">令牌只保存在当前页面内存中，不会写入 Cookie 或本地存储，刷新页面后需重新输入。</p>
    </form>

    <div id="status-panel" class="status-panel" hidden>
      <div class="status-grid">
        <div><span>当前版本</span><strong id="panel-current">{{.Version}}</strong></div>
        <div><span>最新版本</span><strong id="panel-latest">—</strong></div>
        <div><span>更新状态</span><strong id="panel-state">—</strong></div>
      </div>
      <p class="notice" id="panel-message" hidden></p>
      <div class="actions">
        <button type="button" id="start-update" class="btn btn-primary" disabled>开始升级</button>
        <button type="button" id="refresh-status" class="btn">刷新状态</button>
      </div>
      <p class="hint">升级会拉取新镜像并自动重启容器，期间服务会短暂中断；正在进行的上传、转码或直链代下会中断并需重试，已有分享数据不受影响。</p>
    </div>
  </section>
  <footer class="update-foot">Oh MyGo Share · 仅管理员可执行更新</footer>
</main>
<script nonce="{{.Nonce}}">{{.Script}}</script>
</body>
</html>
`))

func (s *Server) handleUpdatePage(w http.ResponseWriter, r *http.Request) {
	nonce, err := newNonce()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	page := updatePage{
		Nonce:          nonce,
		Version:        s.cfg.Version,
		UpdaterEnabled: s.updaterEnabled(),
		Style:          template.CSS(updatePageCSS),
		Script:         template.JS(updatePageJS),
	}
	var body strings.Builder
	if err := updatePageTemplate.Execute(&body, page); err != nil {
		s.logger.Error("could not render update page", "error", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	setPageHeaders(w, nonce)
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, body.String())
	}
}

func (s *Server) handleUpdateStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.buildUpdateStatus(ctx))
}

func (s *Server) buildUpdateStatus(ctx context.Context) UpdateStatus {
	status := UpdateStatus{
		Version:        s.cfg.Version,
		UpdaterEnabled: s.updaterEnabled(),
		State:          "idle",
	}
	host := s.readHostStatus()
	if host.State != "" {
		status.State = host.State
		status.RequestID = host.RequestID
		status.FromVersion = host.FromVersion
		status.ToVersion = host.ToVersion
		status.Message = host.Message
		status.UpdatedAt = host.UpdatedAt
	}
	if pending := s.pendingUpdateRequest(); pending != nil && host.RequestID != pending.RequestID {
		status.State = "requested"
		status.RequestID = pending.RequestID
		status.FromVersion = s.cfg.Version
		status.ToVersion = pending.TargetVersion
		status.Message = "已提交升级请求，等待宿主机更新器执行"
		status.UpdatedAt = pending.RequestedAt
	}
	latest, err := s.resolveLatestVersion(ctx)
	if err != nil {
		status.LatestError = "无法查询最新版本"
	} else {
		status.LatestVersion = latest
		status.UpdateAvailable = updateAvailable(s.cfg.Version, latest)
	}
	return status
}

func (s *Server) handleUpdateStart(w http.ResponseWriter, r *http.Request) {
	if !s.updaterEnabled() {
		writeError(w, http.StatusServiceUnavailable, "updater_unavailable")
		return
	}
	if s.updateRequestPending() {
		writeError(w, http.StatusConflict, "update_in_progress")
		return
	}
	host := s.readHostStatus()
	if updateStateActive(host.State) && updateStatusFresh(host.UpdatedAt, updateActiveTTL) {
		writeError(w, http.StatusConflict, "update_in_progress")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	latest, err := s.resolveLatestVersion(ctx)
	if err != nil || latest == "" {
		writeError(w, http.StatusBadGateway, "latest_version_unavailable")
		return
	}
	if !updateAvailable(s.cfg.Version, latest) {
		writeJSON(w, http.StatusOK, UpdateStatus{
			Version:        s.cfg.Version,
			LatestVersion:  latest,
			UpdaterEnabled: true,
			State:          "up_to_date",
			Message:        "已是最新版本 " + s.cfg.Version,
			UpdatedAt:      time.Now().UTC().Format(time.RFC3339),
		})
		return
	}
	req := updateRequest{
		RequestID:     newUpdateRequestID(),
		TargetVersion: latest,
		RequestedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.writeUpdateRequest(req); err != nil {
		s.logger.Error("could not write update request", "error", err)
		writeError(w, http.StatusInternalServerError, "update_request_failed")
		return
	}
	s.logger.Info("update requested", "request", req.RequestID, "from", s.cfg.Version, "to", req.TargetVersion)
	writeJSON(w, http.StatusAccepted, UpdateStatus{
		Version:         s.cfg.Version,
		LatestVersion:   latest,
		UpdateAvailable: true,
		UpdaterEnabled:  true,
		State:           "requested",
		RequestID:       req.RequestID,
		FromVersion:     s.cfg.Version,
		ToVersion:       req.TargetVersion,
		Message:         "已提交升级请求，等待宿主机更新器执行",
		UpdatedAt:       req.RequestedAt,
	})
}

func (s *Server) updaterEnabled() bool {
	dir := strings.TrimSpace(s.cfg.UpdateDir)
	if dir == "" {
		return false
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, updateReadyFile))
	return err == nil
}

func (s *Server) readHostStatus() updateHostStatus {
	dir := strings.TrimSpace(s.cfg.UpdateDir)
	if dir == "" {
		return updateHostStatus{State: "idle"}
	}
	data, err := os.ReadFile(filepath.Join(dir, updateStatusFile))
	if err != nil {
		return updateHostStatus{State: "idle"}
	}
	var status updateHostStatus
	if err := json.Unmarshal(data, &status); err != nil || status.State == "" {
		return updateHostStatus{State: "idle"}
	}
	return status
}

func (s *Server) updateRequestPending() bool {
	dir := strings.TrimSpace(s.cfg.UpdateDir)
	if dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, updateRequestDir))
	return err == nil
}

func (s *Server) pendingUpdateRequest() *updateRequest {
	dir := strings.TrimSpace(s.cfg.UpdateDir)
	if dir == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, updateRequestDir, updateRequestFile))
	if err != nil {
		return nil
	}
	var req updateRequest
	if err := json.Unmarshal(data, &req); err != nil || req.RequestID == "" {
		return nil
	}
	return &req
}

func (s *Server) writeUpdateRequest(req updateRequest) error {
	dir := strings.TrimSpace(s.cfg.UpdateDir)
	if dir == "" {
		return errors.New("update directory is not configured")
	}
	data, err := json.MarshalIndent(req, "", "  ")
	if err != nil {
		return err
	}
	tmpDir := filepath.Join(dir, fmt.Sprintf("request.tmp.%s", req.RequestID))
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmpDir, updateRequestFile), data, 0o600); err != nil {
		_ = os.RemoveAll(tmpDir)
		return err
	}
	if err := os.Rename(tmpDir, filepath.Join(dir, updateRequestDir)); err != nil {
		_ = os.RemoveAll(tmpDir)
		return err
	}
	return nil
}

func updateStateActive(state string) bool {
	switch state {
	case "requested", "pulling", "recreating":
		return true
	default:
		return false
	}
}

func updateStatusFresh(raw string, ttl time.Duration) bool {
	if strings.TrimSpace(raw) == "" {
		return true
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return true
	}
	return time.Since(parsed) < ttl
}

func newUpdateRequestID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(value[:])
}

func (s *Server) resolveLatestVersion(ctx context.Context) (string, error) {
	s.updateMu.Lock()
	if !s.latestChecked.IsZero() {
		ttl := 5 * time.Minute
		if s.latestErr != nil {
			ttl = 30 * time.Second
		}
		if time.Since(s.latestChecked) < ttl {
			latest, err := s.latestVersion, s.latestErr
			s.updateMu.Unlock()
			return latest, err
		}
	}
	s.updateMu.Unlock()

	latest, err := s.versionResolver(ctx)
	s.updateMu.Lock()
	s.latestChecked = time.Now()
	s.latestVersion = latest
	s.latestErr = err
	s.updateMu.Unlock()
	return latest, err
}

func fetchLatestShareVersion(ctx context.Context, client *http.Client) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, shareTagsURL+"?per_page=100", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "oh-mygo-music-share-server")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github tags: HTTP %d", resp.StatusCode)
	}
	var refs []struct {
		Ref string `json:"ref"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&refs); err != nil {
		return "", err
	}
	latest := ""
	const prefix = "refs/tags/share-server-"
	for _, ref := range refs {
		if !strings.HasPrefix(ref.Ref, prefix) {
			continue
		}
		version := strings.TrimPrefix(ref.Ref, prefix)
		if _, ok := parseShareVersion(version); !ok {
			continue
		}
		if latest == "" || compareShareVersion(version, latest) > 0 {
			latest = version
		}
	}
	if latest == "" {
		return "", errors.New("no share-server release tags found")
	}
	return latest, nil
}

func updateAvailable(current, latest string) bool {
	if latest == "" {
		return false
	}
	if _, ok := parseShareVersion(latest); !ok {
		return false
	}
	if strings.EqualFold(current, latest) {
		return false
	}
	if _, ok := parseShareVersion(current); !ok {
		return true
	}
	return compareShareVersion(latest, current) > 0
}

func parseShareVersion(raw string) ([3]int, bool) {
	match := shareVersionPattern.FindStringSubmatch(strings.TrimSpace(raw))
	if match == nil {
		return [3]int{}, false
	}
	var parts [3]int
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return [3]int{}, false
		}
		parts[i] = n
	}
	return parts, true
}

func compareShareVersion(a, b string) int {
	av, aok := parseShareVersion(a)
	bv, bok := parseShareVersion(b)
	if !aok && !bok {
		return strings.Compare(a, b)
	}
	if !aok {
		return -1
	}
	if !bok {
		return 1
	}
	for i := 0; i < 3; i++ {
		if av[i] > bv[i] {
			return 1
		}
		if av[i] < bv[i] {
			return -1
		}
	}
	return 0
}
