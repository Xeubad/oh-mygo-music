package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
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
	savedHTTP := updateHTTP
	defer func() {
		updateMirrorPrefixes = saved
		updateHTTP = savedHTTP
	}()

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "from-mirror")
	}))
	defer good.Close()

	updateMirrorPrefixes = []string{bad.URL + "/", good.URL + "/"}
	body, err := mirrorSource{repo: "o/n"}.get(context.Background(), "https://unreachable.example/file")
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

// 清单从 release 的资产里挑本平台那一份，而不是随便拿一个。
func TestMirrorSourceManifestPicksPlatform(t *testing.T) {
	want := "update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json"
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases/latest"):
			json.NewEncoder(w).Encode(map[string]any{
				"assets": []map[string]string{
					{"name": "update-other-platform.json", "browser_download_url": server.URL + "/wrong.json"},
					{"name": want, "browser_download_url": server.URL + "/right.json"},
				},
			})
		case r.URL.Path == "/right.json":
			io.WriteString(w, `{"version":"1.2.3"}`)
		default:
			http.Error(w, "unexpected "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer server.Close()

	body, err := mirrorSource{repo: "o/n", api: server.URL}.Manifest(context.Background(), false)
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "1.2.3") {
		t.Fatalf("got %q, want the platform manifest", data)
	}
}

// 没有本平台清单时报错，而不是把别的平台的清单当自己的。
func TestMirrorSourceManifestMissingPlatform(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"assets": []map[string]string{{"name": "update-other.json", "browser_download_url": ""}},
		})
	}))
	defer server.Close()

	if _, err := (mirrorSource{repo: "o/n", api: server.URL}).Manifest(context.Background(), false); err == nil {
		t.Fatal("expected an error when the platform's manifest is missing")
	}
}
