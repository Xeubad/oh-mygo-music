//go:build windows

package app

import (
	"bytes"
	"image/jpeg"
	"os"
	"testing"
)

// TestSystemHEIFSample 用真实 HEIC 样本验证系统解码器；样本不在仓库里，
// 没设 HEIC_SAMPLE 时跳过。
func TestSystemHEIFSample(t *testing.T) {
	path := os.Getenv("HEIC_SAMPLE")
	if path == "" {
		t.Skip("set HEIC_SAMPLE to a .heic file to test the system decoder")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jpg, err := heifToJPEG(b)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width < 64 || cfg.Height < 64 {
		t.Fatalf("decoded too small: %dx%d", cfg.Width, cfg.Height)
	}
	if out := os.Getenv("HEIC_OUT"); out != "" {
		if err := os.WriteFile(out, jpg, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("decoded %dx%d, %d bytes", cfg.Width, cfg.Height, len(jpg))
}
