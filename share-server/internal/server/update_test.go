package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeHostUpdateStatus(t *testing.T, dir string, status updateHostStatus) {
	t.Helper()
	data, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, updateStatusFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeUpdaterDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, updateReadyFile), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// /update 未登录只显示令牌输入和当前版本，不触发版本查询。
func TestUpdatePageShowsVersionWithoutAuth(t *testing.T) {
	server, _, _ := newTestServer(t)
	server.cfg.Version = "v0.2.1"
	server.cfg.UpdateDir = makeUpdaterDir(t)
	handler := server.Handler()

	recorder := do(handler, "GET", "/update", nil, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("update page = %d, want 200", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "v0.2.1") || !strings.Contains(body, `id="token-input"`) {
		t.Errorf("update page missing version or token form: %s", body)
	}
	if strings.Contains(body, "SHARE_TOKEN_VALUE") {
		t.Error("update page leaked token")
	}
	if head := do(handler, "HEAD", "/update", nil, nil); head.Code != http.StatusOK {
		t.Errorf("HEAD /update = %d, want 200", head.Code)
	}
}

// 更新状态接口需要管理员令牌，并返回当前/最新版本与更新器启用状态。
func TestUpdateStatusRequiresAuthAndReportsVersions(t *testing.T) {
	server, _, _ := newTestServer(t)
	server.cfg.Version = "v0.2.1"
	server.cfg.UpdateDir = makeUpdaterDir(t)
	server.versionResolver = func(context.Context) (string, error) { return "v0.2.2", nil }
	handler := server.Handler()

	if rec := do(handler, "GET", "/api/update/status", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated status = %d, want 401", rec.Code)
	}
	rec := do(handler, "GET", "/api/update/status", nil, adminHeaders(nil))
	status := decode[UpdateStatus](t, rec, http.StatusOK)
	if status.Version != "v0.2.1" || status.LatestVersion != "v0.2.2" || !status.UpdateAvailable || !status.UpdaterEnabled || status.State != "idle" {
		t.Errorf("status = %+v", status)
	}
}

// 已是最新版本时提交升级不写请求、不重启容器。
func TestUpdateStartUpToDate(t *testing.T) {
	server, _, _ := newTestServer(t)
	server.cfg.Version = "v0.2.2"
	server.cfg.UpdateDir = makeUpdaterDir(t)
	server.versionResolver = func(context.Context) (string, error) { return "v0.2.2", nil }
	handler := server.Handler()

	rec := do(handler, "POST", "/api/update", nil, adminHeaders(nil))
	result := decode[UpdateStatus](t, rec, http.StatusOK)
	if result.State != "up_to_date" || result.UpdateAvailable {
		t.Errorf("result = %+v, want up_to_date", result)
	}
	if _, err := os.Stat(filepath.Join(server.cfg.UpdateDir, updateRequestDir)); !os.IsNotExist(err) {
		t.Errorf("request dir should not be created when up to date: %v", err)
	}
}

// 提出升级会原子写入请求目录，并阻止重复触发；宿主机状态可被查询。
func TestUpdateStartWritesRequestAndTracksHostStatus(t *testing.T) {
	server, _, _ := newTestServer(t)
	server.cfg.Version = "v0.2.1"
	server.cfg.UpdateDir = makeUpdaterDir(t)
	server.versionResolver = func(context.Context) (string, error) { return "v0.2.2", nil }
	handler := server.Handler()

	rec := do(handler, "POST", "/api/update", nil, adminHeaders(nil))
	accepted := decode[UpdateStatus](t, rec, http.StatusAccepted)
	if accepted.State != "requested" || accepted.RequestID == "" || accepted.ToVersion != "v0.2.2" {
		t.Fatalf("accepted = %+v", accepted)
	}
	requestData, err := os.ReadFile(filepath.Join(server.cfg.UpdateDir, updateRequestDir, updateRequestFile))
	if err != nil {
		t.Fatalf("update request not written: %v", err)
	}
	var req updateRequest
	if err := json.Unmarshal(requestData, &req); err != nil || req.RequestID != accepted.RequestID || req.TargetVersion != "v0.2.2" {
		t.Errorf("request = %+v (err %v)", req, err)
	}

	statusRec := do(handler, "GET", "/api/update/status", nil, adminHeaders(nil))
	status := decode[UpdateStatus](t, statusRec, http.StatusOK)
	if status.State != "requested" || status.RequestID != accepted.RequestID {
		t.Errorf("pending status = %+v", status)
	}

	duplicate := do(handler, "POST", "/api/update", nil, adminHeaders(nil))
	if duplicate.Code != http.StatusConflict {
		t.Errorf("duplicate update = %d, want 409", duplicate.Code)
	}

	if err := os.RemoveAll(filepath.Join(server.cfg.UpdateDir, updateRequestDir)); err != nil {
		t.Fatal(err)
	}
	writeHostUpdateStatus(t, server.cfg.UpdateDir, updateHostStatus{
		State: "pulling", RequestID: accepted.RequestID, FromVersion: "v0.2.1", ToVersion: "v0.2.2", UpdatedAt: "2099-01-01T00:00:00Z",
	})
	pulling := decode[UpdateStatus](t, do(handler, "GET", "/api/update/status", nil, adminHeaders(nil)), http.StatusOK)
	if pulling.State != "pulling" || pulling.RequestID != accepted.RequestID {
		t.Errorf("pulling status = %+v", pulling)
	}
	if active := do(handler, "POST", "/api/update", nil, adminHeaders(nil)); active.Code != http.StatusConflict {
		t.Errorf("update while pulling = %d, want 409", active.Code)
	}

	server.cfg.Version = "v0.2.2"
	server.versionResolver = func(context.Context) (string, error) { return "v0.2.2", nil }
	writeHostUpdateStatus(t, server.cfg.UpdateDir, updateHostStatus{
		State: "succeeded", RequestID: accepted.RequestID, FromVersion: "v0.2.1", ToVersion: "v0.2.2",
		Message: "升级完成", UpdatedAt: "2026-12-20T12:00:00Z",
	})
	done := decode[UpdateStatus](t, do(handler, "GET", "/api/update/status", nil, adminHeaders(nil)), http.StatusOK)
	if done.State != "succeeded" || done.UpdateAvailable || done.Version != "v0.2.2" {
		t.Errorf("done status = %+v", done)
	}
}

// 无宿主机更新器时返回 updater_unavailable，并仍可读取回滚结果。
func TestUpdateUnavailableAndRollbackStatus(t *testing.T) {
	server, _, _ := newTestServer(t)
	server.cfg.Version = "v0.2.1"
	server.versionResolver = func(context.Context) (string, error) { return "v0.2.2", nil }
	handler := server.Handler()

	if rec := do(handler, "POST", "/api/update", nil, adminHeaders(nil)); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "updater_unavailable") {
		t.Errorf("disabled update = %d %s", rec.Code, rec.Body.String())
	}
	status := decode[UpdateStatus](t, do(handler, "GET", "/api/update/status", nil, adminHeaders(nil)), http.StatusOK)
	if status.UpdaterEnabled {
		t.Errorf("status updaterEnabled = true, want false")
	}

	server.cfg.UpdateDir = makeUpdaterDir(t)
	writeHostUpdateStatus(t, server.cfg.UpdateDir, updateHostStatus{
		State: "rolled_back", FromVersion: "v0.2.1", ToVersion: "v0.2.2", Message: "新镜像健康检查失败，已回滚", UpdatedAt: "2026-12-20T12:00:00Z",
	})
	rolled := decode[UpdateStatus](t, do(handler, "GET", "/api/update/status", nil, adminHeaders(nil)), http.StatusOK)
	if rolled.State != "rolled_back" || !rolled.UpdateAvailable || !strings.Contains(rolled.Message, "回滚") {
		t.Errorf("rolled back status = %+v", rolled)
	}
}

// 版本比较与 GitHub 标签解析只接受 share-server-vX.Y.Z 格式并按语义版本排序。
func TestFetchLatestShareVersion(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if !strings.HasPrefix(req.URL.Path, "/repos/") || !strings.HasSuffix(req.URL.Path, "/git/matching-refs/tags/share-server-v") {
			return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		body := `[
			{"ref":"refs/tags/share-server-v0.2.1"},
			{"ref":"refs/tags/share-server-v0.2.10"},
			{"ref":"refs/tags/share-server-v0.2.2"},
			{"ref":"refs/tags/share-server-v0.2.2-rc1"},
			{"ref":"refs/tags/v1.0.9-0.0.20"}
		]`
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}

	latest, err := fetchLatestShareVersion(context.Background(), client)
	if err != nil {
		t.Fatalf("fetchLatestShareVersion: %v", err)
	}
	if latest != "v0.2.10" {
		t.Errorf("latest = %q, want v0.2.10", latest)
	}
	if !updateAvailable("v0.2.1", "v0.2.10") || updateAvailable("v0.2.10", "v0.2.10") || updateAvailable("v0.2.10", "v0.2.2") {
		t.Error("updateAvailable comparison mismatch")
	}
	if !updateAvailable("dev", "v0.2.2") {
		t.Error("dev build should see available release")
	}
}
