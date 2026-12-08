package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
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

// 舞台配置整包校验：样式、背景、节拍和配色任一非法即拒绝；理由截断，
// 逐词色与图标按白名单过滤。
func TestStageConfigBoundedOutput(t *testing.T) {
	colors := StagePalette{Background: "#182437", Primary: "#ffffff", Secondary: "#ddeeff", Accent: "#eeaa66"}
	styles := []StageChoice{{ID: "classic", Description: "Flow"}, {ID: "partita", Description: "Steps"}}
	backgrounds := []StageChoice{{ID: "latent", Description: "Latent"}, {ID: "sora", Description: "Sora"}}
	var body any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := json.Marshal(body)
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": Message{Role: "assistant", Content: string(raw)}}}})
	}))
	defer server.Close()
	client := NewClient(Config{BaseURL: server.URL, Model: "fixture"})
	generate := func() (StageConfig, error) {
		return GenerateStageConfig(context.Background(), client, "Song", "", "风和海", "", styles, backgrounds)
	}
	valid := StageConfig{
		StageTheme: StageTheme{Dark: colors, Light: colors,
			WordColors: []StageWordColor{{Word: "海", Color: "#4499dd"}, {Word: "secret", Color: "#eeccaa"}},
			Icons:      []string{"Moon", "https://invalid.example/icon", "Wind"}},
		Style: "classic", Background: "latent", Beats: "on", Reason: strings.Repeat("长", 200),
	}
	body = valid
	got, err := generate()
	if err != nil || got.Style != "classic" || len([]rune(got.Reason)) != 121 || !got.Dark.Valid() {
		t.Fatalf("valid config rejected: %+v, %v", got, err)
	}
	if len(got.WordColors) != 1 || got.WordColors[0].Word != "海" || len(got.Icons) != 2 {
		t.Fatalf("unbounded options survived: %+v / %+v", got.WordColors, got.Icons)
	}
	for name, mutate := range map[string]func(*StageConfig){
		"unknown style":  func(c *StageConfig) { c.Style = "missing" },
		"url background": func(c *StageConfig) { c.Background = "url" },
		"beats":          func(c *StageConfig) { c.Beats = "maybe" },
		"invalid color":  func(c *StageConfig) { c.Light.Primary = "red" },
	} {
		broken := valid
		mutate(&broken)
		body = broken
		if _, err := generate(); !errors.Is(err, ErrInvalidStageConfig) {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
}
