package stagevideo

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// 解压只能把 bin/ 下的文件放进目标目录，压缩包里跳出目录的条目要丢掉。
func TestExtractFFmpegStaysInDirectory(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "ffmpeg.zip")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(file)
	add := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	add("bundle/bin/ffmpeg.exe", "exe")
	add("bundle/bin/avcodec-1.dll", "dll")
	add("bundle/README", "readme")
	add("bundle/bin/../../evil.txt", "bad")
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	file.Close()

	dir := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractFFmpeg(archive, dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ffmpeg.exe", "avcodec-1.dll"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s was not extracted: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "README")); err == nil {
		t.Fatal("a file outside bin/ was extracted")
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "evil.txt")); err == nil {
		t.Fatal("an entry escaped the target directory")
	}
}
