package mv

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 搜索结果的字段按约定映射；artistName 缺失时从 artists 拼。
func TestNeteaseSearchMapsCandidates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cloudsearch" {
			t.Errorf("path = %s, want /cloudsearch", r.URL.Path)
		}
		if got := r.URL.Query().Get("type"); got != "1004" {
			t.Errorf("type = %q, want 1004", got)
		}
		io.WriteString(w, `{"code":200,"result":{"mvs":[
			{"id":123,"name":"晴天 MV","artistName":"Jay","duration":269000,"cover":"https://img/1.jpg"},
			{"id":456,"name":"手写的从前","artists":[{"name":"Jay"},{"name":"Someone"}],"duration":180000}
		]}}`)
	}))
	defer server.Close()

	source := NewNetease(server.URL, "", QualityOptions{})
	found, err := source.Search(context.Background(), "晴天")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("candidates = %d, want 2", len(found))
	}
	first := found[0]
	if first.Source != SourceNetease || first.VideoID != "123" || first.Title != "晴天 MV" ||
		first.Uploader != "Jay" || first.Duration != 269*time.Second || first.Thumbnail != "https://img/1.jpg" {
		t.Errorf("first candidate = %+v", first)
	}
	if found[1].Uploader != "Jay / Someone" {
		t.Errorf("fallback uploader = %q", found[1].Uploader)
	}
}

// 有直链时解析成可播放流，并带上用户请求的清晰度档位。
func TestNeteaseResolveReturnsStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mv/url" {
			t.Errorf("path = %s, want /mv/url", r.URL.Path)
		}
		if got := r.URL.Query().Get("r"); got != "720" {
			t.Errorf("r = %q, want 720", got)
		}
		io.WriteString(w, `{"code":200,"data":{"url":"https://cdn.example/a.mp4","freeTrialInfo":null}}`)
	}))
	defer server.Close()

	source := NewNetease(server.URL, "", QualityOptions{MaxHeight: 720})
	resolved, err := source.Resolve(context.Background(), "123")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved.URL != "https://cdn.example/a.mp4" || resolved.Kind != "netease" {
		t.Errorf("resolved = %+v", resolved)
	}
	if resolved.Expired(time.Now()) {
		t.Error("fresh stream reported as expired")
	}
}

// 只有试看片段或没有直链都算这个源失败，交给上层换源。
func TestNeteaseResolveRejectsIncompleteStream(t *testing.T) {
	cases := []struct {
		name string
		body string
		want error
	}{
		{"trial", `{"code":200,"data":{"url":"https://cdn.example/a.mp4","freeTrialInfo":{"start":0,"end":30}}}`, ErrTrialOnly},
		{"no url", `{"code":200,"data":{"url":"","freeTrialInfo":null}}`, nil},
		{"sign in", `{"code":301,"msg":"need login"}`, ErrUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, tc.body)
			}))
			defer server.Close()

			source := NewNetease(server.URL, "", QualityOptions{})
			_, err := source.Resolve(context.Background(), "123")
			if err == nil {
				t.Fatal("Resolve succeeded, want error")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}
