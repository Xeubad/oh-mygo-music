package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// Folia resolves the Nebbia dictionary relative to the document, not its JS module.
func TestStageDocumentResources(t *testing.T) {
	s, _, _ := newTestServer(t)
	defer s.Close()
	page, _ := url.Parse("/_stage/mygo/index.html")
	index := do(s.Handler(), "GET", page.Path, nil, nil)
	for _, ref := range regexp.MustCompile(`(?:href="|src="|url\()([^)"]+)`).FindAllStringSubmatch(index.Body.String(), -1) {
		u, err := page.Parse(ref[1])
		if err != nil || u.Host != "" {
			t.Fatalf("invalid stage asset reference %q", ref[1])
		}
		res := do(s.Handler(), "GET", u.Path, nil, nil)
		if res.Code != http.StatusOK || res.Body.Len() == 0 || res.Header().Get("Content-Type") == "" {
			t.Fatalf("unusable resource %s: %d %s", u.Path, res.Code, res.Header().Get("Content-Type"))
		}
	}
	dictionary, _ := page.Parse("./nebbia-strokes.json")
	res := do(s.Handler(), "GET", dictionary.Path, nil, nil)
	if res.Code != http.StatusOK || !strings.HasPrefix(res.Header().Get("Content-Type"), "application/json") || res.Body.Len() == 0 {
		t.Fatalf("Nebbia strokes: %s returned %d", dictionary.Path, res.Code)
	}
}

// Browser compression must serve the original Folia bytes and respect clients that disable gzip.
func TestStageAssetNegotiation(t *testing.T) {
	s, _, _ := newTestServer(t)
	defer s.Close()
	url := "/_stage/mygo/mods/blank/client.mjs"
	plain := do(s.Handler(), "GET", url, nil, map[string]string{"Accept-Encoding": "gzip;q=0, br"})
	compressed := do(s.Handler(), "GET", url, nil, map[string]string{"Accept-Encoding": "br, gzip, deflate"})
	if plain.Header().Get("Content-Encoding") != "" || compressed.Header().Get("Content-Encoding") != "gzip" || compressed.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("gzip not negotiated: %v", compressed.Header())
	}
	reader, err := gzip.NewReader(compressed.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil || len(data) == 0 || !bytes.Equal(data, plain.Body.Bytes()) {
		t.Fatalf("decoded stage module differs: %v", err)
	}
}

// Preview thumbnails must carry their own content ETag rather than reusing stage.zip's ETag.
func TestStagePreviewETagIndependentFromArchive(t *testing.T) {
	s, _, _ := newTestServer(t)
	defer s.Close()
	res := do(s.Handler(), "GET", "/_stage-previews/classic.jpg", nil, nil)
	if res.Code != http.StatusOK || res.Body.Len() == 0 {
		t.Fatalf("preview returned %d (%d bytes)", res.Code, res.Body.Len())
	}
	etag := res.Header().Get("ETag")
	if etag == "" || etag == stageArchiveETag {
		t.Fatalf("preview ETag %q must be non-empty and independent of stage.zip ETag %q", etag, stageArchiveETag)
	}
	cached := do(s.Handler(), "GET", "/_stage-previews/classic.jpg", nil, map[string]string{"If-None-Match": etag})
	if cached.Code != http.StatusNotModified {
		t.Fatalf("conditional request returned %d, want 304", cached.Code)
	}
}
