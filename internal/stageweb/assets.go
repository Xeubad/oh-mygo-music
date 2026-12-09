// Package stageweb serves the pinned Folia renderer built by build.py.
package stageweb

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"io/fs"
	"sync"
)

//go:embed stage.zip
var archive []byte

// 压缩包只建一次目录索引，舞台分块及词典按需解压。
var Assets = sync.OnceValues(func() (fs.FS, error) {
	return zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
})
