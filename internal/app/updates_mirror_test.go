package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"
)

// 镜像前缀按原地址整段挂在后面，非 https 的地址不加。
func TestMirrorURLs(t *testing.T) {
	saved := updateMirrorPrefixes
	updateMirrorPrefixes = []string{"https://a.example/", "https://b.example/"}
	defer func() { updateMirrorPrefixes = saved }()

	got := mirrorURLs("https://github.com/x/y/releases/download/v1/f.tar.gz")
	want := []string{
		"https://a.example/https://github.com/x/y/releases/download/v1/f.tar.gz",
		"https://b.example/https://github.com/x/y/releases/download/v1/f.tar.gz",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d mirrors, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("mirror %d = %q, want %q", i, got[i], want[i])
		}
	}
	if len(mirrorURLs("http://plain.example/f")) != 0 {
		t.Fatal("plain http should not be mirrored")
	}
}

// 直连失败时按顺序换镜像，取到第一个能用的。
func TestMirrorSourceFallsBack(t *testing.T) {
	saved := updateMirrorPrefixes
	defer func() { updateMirrorPrefixes = saved }()

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "from-mirror")
	}))
	defer good.Close()

	updateMirrorPrefixes = []string{bad.URL + "/", good.URL + "/"}
	body, err := mirrorSource{repo: "o/n"}.get(context.Background(), "https://127.0.0.1:1/file")
	if err != nil {
		t.Fatalf("expected a mirror to answer: %v", err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "from-mirror" {
		t.Fatalf("got %q, want the working mirror's body", data)
	}
}

// 多路都可用时先取测速最快的那一路，而不是死按声明顺序。
func TestMirrorSourcePrefersFastest(t *testing.T) {
	saved := updateMirrorPrefixes
	defer func() { updateMirrorPrefixes = saved }()

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		io.WriteString(w, "slow")
	}))
	defer slow.Close()
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "fast")
	}))
	defer fast.Close()

	updateMirrorPrefixes = []string{slow.URL + "/", fast.URL + "/"}
	body, err := mirrorSource{repo: "o/n"}.get(context.Background(), "https://127.0.0.1:1/file")
	if err != nil {
		t.Fatalf("expected a mirror to answer: %v", err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "fast" {
		t.Fatalf("got %q, want the fastest mirror's body", data)
	}
}

// 清单直接取 latest 资产的本平台文件名。
func TestMirrorSourceManifestUsesPlatformAsset(t *testing.T) {
	wantPath := "/o/n/releases/latest/download/update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != wantPath {
			http.Error(w, "unexpected "+r.URL.Path, http.StatusNotFound)
			return
		}
		io.WriteString(w, `{"version":"1.2.3"}`)
	}))
	defer server.Close()

	saved := updateMirrorPrefixes
	updateMirrorPrefixes = nil
	defer func() { updateMirrorPrefixes = saved }()

	body, err := mirrorSource{repo: "o/n", base: server.URL}.Manifest(context.Background(), false)
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"version":"1.2.3"}` {
		t.Fatalf("got %q, want the platform manifest", data)
	}
}

// 清单可能被镜像篡改，非 GitHub 资产的下载地址一律拒绝。
func TestMirrorSourceOpenRejectsForeignHost(t *testing.T) {
	for _, u := range []string{
		"http://github.com/x/y/releases/download/v1/f",
		"https://127.0.0.1/file",
		"https://example.com/file",
	} {
		if _, err := (mirrorSource{repo: "o/n"}).Open(context.Background(), u); err == nil {
			t.Fatalf("expected %q to be refused", u)
		}
	}
}

// 最新的 release 没有本平台清单时报错。
func TestMirrorSourceManifestMissingPlatform(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()

	saved := updateMirrorPrefixes
	updateMirrorPrefixes = nil
	defer func() { updateMirrorPrefixes = saved }()

	if _, err := (mirrorSource{repo: "o/n", base: server.URL}).Manifest(context.Background(), false); err == nil {
		t.Fatal("expected an error when the platform's manifest is missing")
	}
}
