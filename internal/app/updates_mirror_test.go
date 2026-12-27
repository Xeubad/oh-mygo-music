package app

import (
	"context"
	"fmt"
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
	body, err := mirrorSource{repo: "o/n"}.get(context.Background(), "https://127.0.0.1:1/file", orderByThroughput)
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
	body, err := mirrorSource{repo: "o/n"}.get(context.Background(), "https://127.0.0.1:1/file", orderByThroughput)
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

// HEAD 应答快、实际下载慢的线路不能排在最前，安装包按吞吐实测选路。
func TestMirrorSourcePrefersThroughput(t *testing.T) {
	saved := updateMirrorPrefixes
	defer func() { updateMirrorPrefixes = saved }()

	// 只对 HEAD 立即回应：按响应延迟排序会把它当成最快的一路。
	slowGet := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			return
		}
		time.Sleep(300 * time.Millisecond)
		io.WriteString(w, "slow-get")
	}))
	defer slowGet.Close()
	fastGet := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "fast-get")
	}))
	defer fastGet.Close()

	updateMirrorPrefixes = []string{slowGet.URL + "/", fastGet.URL + "/"}
	body, err := mirrorSource{repo: "o/n"}.get(context.Background(), "https://127.0.0.1:1/file", orderByThroughput)
	if err != nil {
		t.Fatalf("expected a mirror to answer: %v", err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "fast-get" {
		t.Fatalf("got %q, want the mirror that actually downloads faster", data)
	}
}

// 一条线路过了速度门槛还没给够字节就自动换下一路，并从已读位置续传。
func TestMirrorBodySwitchesWhenStalled(t *testing.T) {
	savedWindow, savedBytes := updateGateWindow, updateGateBytes
	updateGateWindow, updateGateBytes = 100*time.Millisecond, 1<<20
	defer func() { updateGateWindow, updateGateBytes = savedWindow, savedBytes }()

	// 实际下载发 10 个字节后卡住；测速用的 Range 请求正常返回。
	stalled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			io.WriteString(w, "AAAAAAAAAABBBBBBBBBB")
			return
		}
		io.WriteString(w, "AAAAAAAAAA")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer stalled.Close()
	// 忽略 Range 的线路：openBody 丢弃已经下载过的前 10 个字节。
	complete := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "AAAAAAAAAABBBBBBBBBB")
	}))
	defer complete.Close()

	ctx := context.Background()
	first, err := openBody(ctx, stalled.URL+"/https://127.0.0.1:1/file", 0)
	if err != nil {
		t.Fatal(err)
	}
	mb := &mirrorBody{ctx: ctx, candidates: []string{complete.URL + "/https://127.0.0.1:1/file"}, body: first}
	mb.armGate()
	defer mb.Close()
	data, err := io.ReadAll(mb)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "AAAAAAAAAABBBBBBBBBB" {
		t.Fatalf("got %q, want the stalled mirror's bytes continued by the next", data)
	}
}

// 回归：所有候选都在中途断掉时，只剩原始 http2/断线错误直接抛给用户
// （报错是 "installing the update: downloading: http2: response body closed"）。
// 候选用完后要重探一轮，能续上就继续下。
func TestMirrorBodyRefreshesWhenCandidatesRunOut(t *testing.T) {
	// 第一轮：连接给 10 个字节就断。
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "AAAAAAAAAA")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer first.Close()
	// 重探拿到的线路：从 Range 位置续上余下部分。
	rest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=10-" {
			w.WriteHeader(http.StatusPartialContent)
			io.WriteString(w, "BBBBBBBBBB")
			return
		}
		io.WriteString(w, "AAAAAAAAAABBBBBBBBBB")
	}))
	defer rest.Close()

	ctx := context.Background()
	body, err := openBody(ctx, first.URL+"/https://127.0.0.1:1/file", 0)
	if err != nil {
		t.Fatal(err)
	}
	mb := &mirrorBody{
		ctx: ctx, body: body,
		refresh: func() []string { return []string{rest.URL + "/https://127.0.0.1:1/file"} },
	}
	mb.armGate()
	defer mb.Close()
	data, err := io.ReadAll(mb)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "AAAAAAAAAABBBBBBBBBB" {
		t.Fatalf("got %q, want the refreshed mirror to continue from the byte it stopped at", data)
	}
}

// Preview checks rank both channels by version and reject a mirror serving another tag.
func TestMirrorPreviewManifest(t *testing.T) {
	name := "update-" + runtime.GOOS + "-" + runtime.GOARCH + ".json"
	asset := `"assets":[{"name":"` + name + `","browser_download_url":"https://invalid.example/file"}]`
	preview := `{"tag_name":"v1.0.0-0.0.19","prerelease":true,` + asset + `}`
	stable := `{"tag_name":"v1.0.0-0.0.20","prerelease":false,` + asset + `}`
	filtered := `{"tag_name":"v1.0.0-0.0.99","draft":true,` + asset + `},
		{"tag_name":"v1.0.0-0.0.98","assets":[{"name":"other.json"}]},
		{"tag_name":"v9.0.0-beta.8",` + asset + `},
		{"tag_name":"v9.0.0",` + asset + `}`
	for _, tc := range []struct {
		name, list, tag, version string
		fail                     bool
	}{
		{"preview", `[{"tag_name":"v1.0.0-0.0.9",` + asset + `},` + filtered + `,` + preview + `]`, "v1.0.0-0.0.19", "1.0.0-0.0.19", false},
		{"higher stable", `[` + preview + `,` + stable + `]`, "v1.0.0-0.0.20", "1.0.0-0.0.20", false},
		{"mismatch", `[` + preview + `]`, "v1.0.0-0.0.19", "1.0.0-0.0.20", true},
		{"wrong repository", `[` + preview + `]`, "v1.0.0-0.0.19", "1.0.0-0.0.19", true},
		{"unavailable", "", "", "1.0.0-0.0.18", false},
		{"invalid", "not JSON", "", "1.0.0-0.0.18", false},
		{"no match", `[` + filtered + `]`, "", "1.0.0-0.0.18", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := "/o/n/releases/download/" + tc.tag + "/" + name
			if tc.tag == "" {
				path = "/o/n/releases/latest/download/" + name
			}
			repo := "o/n"
			if tc.name == "wrong repository" {
				repo = "other/repo"
			}
			archive := "https://github.com/" + repo + "/releases/download/v" + tc.version + "/client.zip"
			manifest := fmt.Sprintf(`{"version":%q,"url":%q,"notes":"untouched"}`, tc.version, archive)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/o/n/releases":
					if tc.list == "" {
						w.WriteHeader(http.StatusTooManyRequests)
						return
					}
					io.WriteString(w, tc.list)
				case path:
					io.WriteString(w, manifest)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			body, err := mirrorSource{repo: "o/n", base: server.URL}.Manifest(t.Context(), true)
			if err != nil {
				if tc.fail {
					return
				}
				t.Fatal(err)
			}
			defer body.Close()
			data, err := io.ReadAll(body)
			if tc.fail || err != nil || string(data) != manifest {
				t.Fatalf("unexpected manifest %s, error %v", data, err)
			}
		})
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
