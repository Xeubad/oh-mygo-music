package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestKeywordsParsesFencedModelAnswer 检查模型带代码围栏的回答仍能被解析成短词。
func TestKeywordsParsesFencedModelAnswer(t *testing.T) {
	content := "```json\n[\"City Pop\", \"雨天\", \"City Pop\", \"山下达郎\"]\n```"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		})
	}))
	defer srv.Close()

	terms, err := Keywords(context.Background(), NewClient(Config{BaseURL: srv.URL, Model: "m"}), "适合下雨天听的 City Pop")
	if err != nil {
		t.Fatalf("keywords: %v", err)
	}
	want := []string{"City Pop", "雨天", "山下达郎"}
	if len(terms) != len(want) {
		t.Fatalf("terms = %v, want %v", terms, want)
	}
	for i := range want {
		if terms[i] != want[i] {
			t.Errorf("terms[%d] = %q, want %q", i, terms[i], want[i])
		}
	}
}

// TestKeywordsFallsBackToQuery 检查模型给出不可解析内容时退回整句，调用方仍能搜索。
func TestKeywordsFallsBackToQuery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": "我不确定"}}},
		})
	}))
	defer srv.Close()

	terms, err := Keywords(context.Background(), NewClient(Config{BaseURL: srv.URL, Model: "m"}), "写代码的纯音乐")
	if err != nil {
		t.Fatalf("keywords: %v", err)
	}
	if len(terms) != 1 || terms[0] != "写代码的纯音乐" {
		t.Fatalf("terms = %v, want the query itself", terms)
	}
}
