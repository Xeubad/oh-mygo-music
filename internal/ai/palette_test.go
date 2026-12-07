package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 模型可以建议逐词颜色与本地图标；未经授权的歌词或任意外部资源不能进入主题。
func TestStageThemeBoundedOutput(t *testing.T) {
	colors := StagePalette{Background: "#182437", Primary: "#ffffff", Secondary: "#ddeeff", Accent: "#eeaa66"}
	payload := StageTheme{Dark: colors, Light: colors, WordColors: []StageWordColor{{"海", "#4499dd"}, {"secret", "#eeccaa"}, {"风", "red"}}, Icons: []string{"Moon", "https://invalid.example/icon", "Wind"}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := json.Marshal(payload)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": Message{Role: "assistant", Content: string(body)}}}})
	}))
	defer server.Close()
	c := NewClient(Config{BaseURL: server.URL, Model: "fixture"})
	for _, excerpt := range []string{"", "风和海"} {
		got, err := GenerateStagePalette(context.Background(), c, "Song", "", excerpt)
		if err != nil || !got.Valid() || len(got.Icons) != 2 {
			t.Fatalf("invalid theme: %+v, %v", got, err)
		}
		if excerpt == "" && len(got.WordColors) != 0 || excerpt != "" && (len(got.WordColors) != 1 || got.WordColors[0].Word != "海") {
			t.Fatalf("unauthorized keywords %+v", got.WordColors)
		}
	}
}
