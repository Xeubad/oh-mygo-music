package app

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// 桌面端与分享服务嵌入的 stage.zip 必须保持字节一致，避免两端舞台渲染引擎版本漂移。
func TestStageArchiveMatchesShareServer(t *testing.T) {
	desktopZip, err := os.ReadFile(filepath.Join("..", "stageweb", "stage.zip"))
	if err != nil {
		t.Fatal(err)
	}
	shareZip, err := os.ReadFile(filepath.Join("..", "..", "share-server", "internal", "server", "stage.zip"))
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(desktopZip) != sha256.Sum256(shareZip) {
		t.Fatal("internal/stageweb/stage.zip differs from share-server/internal/server/stage.zip")
	}
}

// 桌面端舞台样式和背景目录必须与 share-server 前端 share.js 保持一致。
func TestStageCatalogParityWithShareServer(t *testing.T) {
	jsBytes, err := os.ReadFile(filepath.Join("..", "..", "share-server", "internal", "server", "web", "share.js"))
	if err != nil {
		t.Fatal(err)
	}
	js := string(jsBytes)

	styleSection := regexp.MustCompile(`(?s)var STAGE_STYLES = \[(.*?)\];`).FindStringSubmatch(js)
	if len(styleSection) < 2 {
		t.Fatal("STAGE_STYLES block not found in share.js")
	}
	jsStyles := map[string]bool{}
	for _, m := range regexp.MustCompile(`\{\s*id:\s*'([^']+)'`).FindAllStringSubmatch(styleSection[1], -1) {
		jsStyles[m[1]] = true
	}
	desktopStyles := map[string]bool{}
	for _, st := range stageStyles {
		desktopStyles[stageStyleID(st.id)] = true
	}
	for id := range desktopStyles {
		if !jsStyles[id] {
			t.Errorf("desktop stage style %q missing from share.js", id)
		}
	}
	for id := range jsStyles {
		if !desktopStyles[id] {
			t.Errorf("share.js stage style %q missing from desktop stageStyles", id)
		}
	}

	bgSection := regexp.MustCompile(`(?s)var STAGE_BACKGROUNDS = \[(.*?)\];`).FindStringSubmatch(js)
	if len(bgSection) < 2 {
		t.Fatal("STAGE_BACKGROUNDS block not found in share.js")
	}
	jsBgs := map[string]bool{}
	for _, m := range regexp.MustCompile(`\{\s*id:\s*'([^']+)'`).FindAllStringSubmatch(bgSection[1], -1) {
		jsBgs[m[1]] = true
	}
	for _, bg := range stageBackgrounds {
		if bg.id == "url" {
			continue
		}
		if !jsBgs[bg.id] {
			t.Errorf("desktop stage background %q missing from share.js", bg.id)
		}
	}
}
