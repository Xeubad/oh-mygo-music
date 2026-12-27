package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

//go:embed stage.zip
var stageArchive []byte

//go:embed stagepreviews/*.jpg
var stagePreviewAssets embed.FS

var stageArchiveETag = func() string {
	sum := sha256.Sum256(stageArchive)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}()

var openStageAssets = sync.OnceValues(func() (map[string]*zip.File, error) {
	reader, err := zip.NewReader(bytes.NewReader(stageArchive), int64(len(stageArchive)))
	if err != nil {
		return nil, err
	}
	assets := make(map[string]*zip.File, len(reader.File))
	for _, f := range reader.File {
		assets[f.Name] = f
	}
	return assets, nil
})

// ZIP and gzip both contain raw DEFLATE. Wrap the already compressed Folia
// chunks instead of inflating and recompressing megabytes for each listener.
func stageGzip(f *zip.File) (io.Reader, error) {
	raw, err := f.OpenRaw()
	if err != nil {
		return nil, err
	}
	header := []byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 255}
	var trailer [8]byte
	binary.LittleEndian.PutUint32(trailer[:4], f.CRC32)
	binary.LittleEndian.PutUint32(trailer[4:], uint32(f.UncompressedSize64))
	return io.MultiReader(bytes.NewReader(header), raw, bytes.NewReader(trailer[:])), nil
}

func acceptsStageGzip(encodings string) bool {
	for _, encoding := range strings.Split(encodings, ",") {
		name, options, ok := strings.Cut(encoding, ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		if !ok {
			return true
		}
		q, err := strconv.ParseFloat(strings.TrimPrefix(strings.TrimSpace(options), "q="), 64)
		return err == nil && q > 0 && q <= 1
	}
	return false
}

func (s *Server) handleStageAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.PathValue("path"), "/")
	if name == "" || strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	name = path.Clean(name)
	// The Nebbia chunk fetches ./nebbia-strokes.json relative to mygo/index.html.
	if name == "mygo/nebbia-strokes.json" {
		name = "nebbia-strokes.json"
	}
	if !fs.ValidPath(name) || name == "." {
		http.NotFound(w, r)
		return
	}
	assets, err := openStageAssets()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "stage_assets_unavailable")
		return
	}
	file := assets[name]
	if file == nil || file.FileInfo().IsDir() {
		http.NotFound(w, r)
		return
	}
	var body io.Reader
	w.Header().Set("Vary", "Accept-Encoding")
	if file.Method == zip.Deflate && file.CompressedSize64+18 < file.UncompressedSize64 && acceptsStageGzip(r.Header.Get("Accept-Encoding")) {
		body, err = stageGzip(file)
		w.Header().Set("Content-Encoding", "gzip")
	} else {
		var plain io.ReadCloser
		plain, err = file.Open()
		if err == nil {
			defer plain.Close()
			body = plain
		}
	}
	if err != nil {
		w.Header().Del("Content-Encoding")
		writeError(w, http.StatusInternalServerError, "stage_assets_unavailable")
		return
	}

	if mimeType := stageAssetContentType(name); mimeType != "" {
		w.Header().Set("Content-Type", mimeType)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	// The entry point and mod filenames are stable across releases, but name
	// hashed chunks. Revalidate them so upgrades don't reference removed files.
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, no-cache")
	}
	etag := `W/` + stageArchiveETag
	w.Header().Set("ETag", etag)
	if match := r.Header.Get("If-None-Match"); match == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, body)
	}
}

func (s *Server) handleStageAction(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

var stagePreviewETags = sync.OnceValue(func() map[string]string {
	entries, err := stagePreviewAssets.ReadDir("stagepreviews")
	if err != nil {
		return nil
	}
	etags := make(map[string]string, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := stagePreviewAssets.ReadFile("stagepreviews/" + entry.Name())
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		etags[entry.Name()] = `"` + hex.EncodeToString(sum[:8]) + `"`
	}
	return etags
})

func (s *Server) handleStagePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	name := path.Clean(strings.TrimPrefix(r.PathValue("name"), "/"))
	if name == "" || strings.Contains(name, "/") || !strings.HasSuffix(name, ".jpg") {
		http.NotFound(w, r)
		return
	}
	file, err := stagePreviewAssets.Open("stagepreviews/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if etag := stagePreviewETags()[name]; etag != "" {
		w.Header().Set("ETag", etag)
		if match := r.Header.Get("If-None-Match"); match != "" && match == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, file)
	}
}

func stageAssetContentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".js"), strings.HasSuffix(name, ".mjs"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".json"):
		return "application/json; charset=utf-8"
	case strings.HasSuffix(name, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(name, ".woff2"):
		return "font/woff2"
	case strings.HasSuffix(name, ".wasm"):
		return "application/wasm"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(name, ".png"):
		return "image/png"
	case strings.HasSuffix(name, ".jpg"), strings.HasSuffix(name, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(name, ".txt"):
		return "text/plain; charset=utf-8"
	default:
		return ""
	}
}
