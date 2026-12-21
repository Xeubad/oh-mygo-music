package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"
)

type editorSnapshot struct {
	ID       string   `json:"id"`
	URL      string   `json:"url"`
	Revision string   `json:"revision"`
	Metadata Metadata `json:"metadata"`
	HasCover bool     `json:"hasCover"`
}

// Editing a published snapshot retains its audio, link and expiration and rejects stale writes.
func TestEditShare(t *testing.T) {
	s, store, _ := newTestServer(t)
	defer s.Close()
	h := s.Handler()
	original := testMetadata()
	original.AccountID, original.SourceURL = "private-account", "https://private-source.example"
	share := publish(t, store, original, "edit-share")
	path := "/api/shares/" + share.ID + "/edit"
	for _, method := range []string{"GET", "PUT"} {
		if got := do(h, method, path, nil, nil); got.Code != 401 {
			t.Fatalf("unauthorized %s = %d", method, got.Code)
		}
		if got := do(h, method, path, nil, adminHeaders(map[string]string{"Origin": "https://elsewhere.example"})); got.Code != 403 {
			t.Fatalf("cross-origin %s = %d", method, got.Code)
		}
	}
	headers := adminHeaders(map[string]string{"Content-Type": "application/json"})
	before := decode[editorSnapshot](t, do(h, "GET", path, nil, headers), 200)
	if before.ID != share.ID || before.Revision == "" || before.Metadata.Title != original.Title || before.HasCover {
		t.Fatalf("unexpected edit snapshot: %+v", before)
	}
	status := decode[editorSnapshot](t, do(h, "GET", "/api/shares/"+share.ID, nil, headers), 200)
	if status.Revision != before.Revision {
		t.Errorf("ready revision = %q, editor = %q", status.Revision, before.Revision)
	}
	store.now = func() time.Time { return share.CreatedAt.Add(15 * time.Minute) }
	do(h, "POST", "/api/public/"+share.ID+"/open", nil, nil)
	m := before.Metadata
	m.Title = "another title"
	m.Lyrics = []LyricLine{{Text: "new line", AtMs: 0, EndMs: 2000}}
	m.StageBg = "url"
	body := editJSON(t, map[string]any{"revision": before.Revision, "metadata": m})
	after := decode[editorSnapshot](t, do(h, "PUT", path, body, headers), 200)
	if after.ID != before.ID || after.URL != before.URL || !strings.HasSuffix(after.URL, "/s/"+share.ID) || after.Revision == before.Revision || after.Metadata.StageBg != "latent" {
		t.Fatalf("updated snapshot: %+v", after)
	}
	if got := do(h, "PUT", path, body, headers); got.Code != 409 {
		t.Errorf("stale edit = %d, want 409", got.Code)
	}
	public := do(h, "GET", "/api/public/"+share.ID, nil, nil)
	p := decode[PublicShare](t, public, 200)
	if p.Title != m.Title || len(p.Lyrics) != 1 || p.Lyrics[0].Text != "new line" || p.ExpiresAt != share.ExpiresAt.UTC().Format(time.RFC3339) {
		t.Fatalf("public share: %+v", p)
	}
	for _, secret := range []string{"private-account", "private-source", "accountId", "sourceId", "revision", "coverHash"} {
		if strings.Contains(public.Body.String(), secret) {
			t.Errorf("public share exposed %s", secret)
		}
	}
	if got := do(h, "GET", "/s/"+share.ID+"/audio", nil, nil); got.Body.String() != testMusicBody {
		t.Fatalf("audio changed: %d", got.Code)
	}
	retryHeaders := adminHeaders(map[string]string{"Content-Type": "application/json", "Idempotency-Key": "edit-share"})
	retry := decode[shareResult](t, do(h, "POST", "/api/shares", jsonBody(t, original), retryHeaders), 200)
	if retry.ID != share.ID || retry.Revision != after.Revision {
		t.Errorf("retry did not return current share: %+v", retry)
	}
	if got := do(h, "POST", "/api/shares/reuse", jsonBody(t, original), headers); got.Code != 204 {
		t.Errorf("reuse of old snapshot = %d", got.Code)
	}
	if reused := decode[shareResult](t, do(h, "POST", "/api/shares/reuse", jsonBody(t, m), headers), 200); reused.ID != share.ID {
		t.Errorf("reused %q instead of edited share", reused.ID)
	}
}

// Cover replacement commits with the metadata, even across failed saves and restarts.
func TestEditShareCover(t *testing.T) {
	s, store, _ := newTestServer(t)
	defer s.Close()
	h := s.Handler()
	old := testPNG(t)
	m := testMetadata()
	m.CoverHash = sha256Hex(old)
	a := createShare(t, h, m, "edit-cover")
	root := "/api/shares/" + a.ID
	if got := do(h, "PUT", root+"/cover", old, adminHeaders(map[string]string{"Content-Type": "image/png"})); got.Code != 204 {
		t.Fatalf("cover upload = %d", got.Code)
	}
	decode[shareResult](t, uploadAudio(t, h, a.ID, "audio/mpeg", 200), 200)
	headers := adminHeaders(map[string]string{"Content-Type": "application/json"})
	path := root + "/edit"
	before := decode[editorSnapshot](t, do(h, "GET", path, nil, headers), 200)
	m.CoverHash, m.Title = "", "new title"
	body := map[string]any{"revision": before.Revision, "metadata": m}
	kept := decode[editorSnapshot](t, do(h, "PUT", path, editJSON(t, body), headers), 200)
	if !kept.HasCover || kept.Metadata.CoverHash != sha256Hex(old) {
		t.Fatalf("metadata-only edit lost cover: %+v", kept)
	}
	body["revision"] = kept.Revision
	for _, invalid := range [][]byte{{}, old[:len(old)-10]} {
		body["cover"] = invalid
		if got := do(h, "PUT", path, editJSON(t, body), headers); got.Code != 422 {
			t.Fatalf("invalid cover = %d", got.Code)
		}
	}
	var next bytes.Buffer
	if err := png.Encode(&next, image.NewRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	body["cover"] = next.Bytes()
	m.CoverHash = sha256Hex([]byte("mismatch"))
	body["metadata"] = m
	if got := do(h, "PUT", path, editJSON(t, body), headers); got.Code != 409 {
		t.Fatalf("cover hash mismatch = %d", got.Code)
	}
	body["metadata"] = kept.Metadata
	payload := editJSON(t, body)
	// Block the index replacement after the server has staged the new cover.
	if err := os.Mkdir(store.indexPath+".tmp", 0700); err != nil {
		t.Fatal(err)
	}
	if got := do(h, "PUT", path, payload, headers); got.Code != 500 {
		t.Fatalf("failed save = %d", got.Code)
	}
	if err := os.Remove(store.indexPath + ".tmp"); err != nil {
		t.Fatal(err)
	}
	if got := do(h, "GET", "/s/"+a.ID+"/cover", nil, nil); !bytes.Equal(got.Body.Bytes(), old) {
		t.Fatal("failed edit replaced the cover")
	}
	after := decode[editorSnapshot](t, do(h, "PUT", path, payload, headers), 200)
	if !after.HasCover || after.Revision == kept.Revision || after.Metadata.CoverHash != sha256Hex(next.Bytes()) {
		t.Fatalf("cover-only edit failed: %+v", after)
	}
	reopened, err := OpenStore(store.dir, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	s.store = reopened
	if got := do(h, "GET", "/s/"+a.ID+"/cover", nil, nil); !bytes.Equal(got.Body.Bytes(), next.Bytes()) {
		t.Fatal("replacement cover lost on restart")
	}
	if got := do(h, "POST", "/api/shares/reuse", jsonBody(t, after.Metadata), headers); got.Code != 200 {
		t.Errorf("new snapshot is not reusable: %d", got.Code)
	}
}

func editJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Stage choices survive publication and each one distinguishes otherwise identical shares.
func TestShareStageChoices(t *testing.T) {
	s, _, _ := newTestServer(t)
	defer s.Close()
	h := s.Handler()
	choices := map[string]any{
		"stageWaveStyle": "halo", "stageDisableNoLyricsWave": true, "stageFontScale": 1.18,
		"stageIntensity": "lively", "stageLanguage": "translation", "stageBeatMode": "cached",
	}
	var m map[string]any
	if err := json.Unmarshal(jsonBody(t, testMetadata()), &m); err != nil {
		t.Fatal(err)
	}
	for k, v := range choices {
		m[k] = v
	}
	headers := adminHeaders(map[string]string{"Content-Type": "application/json", "Idempotency-Key": "stage-choices"})
	share := decode[shareResult](t, do(h, "POST", "/api/shares", editJSON(t, m), headers), 201)
	decode[shareResult](t, uploadAudio(t, h, share.ID, "audio/mpeg", 200), 200)
	public := decode[map[string]any](t, do(h, "GET", "/api/public/"+share.ID, nil, nil), 200)
	for k, v := range choices {
		if public[k] != v {
			t.Errorf("public %s = %v, want %v", k, public[k], v)
		}
		delete(m, k)
		if got := do(h, "POST", "/api/shares/reuse", editJSON(t, m), headers); got.Code != 204 {
			t.Errorf("reuse without %s = %d, want 204", k, got.Code)
		}
		m[k] = v
	}
	for k, v := range map[string]any{"stageWaveStyle": "unknown", "stageFontScale": -1, "stageIntensity": "invalid", "stageLanguage": "other", "stageBeatMode": "invalid"} {
		m[k] = v
		if got := do(h, "POST", "/api/shares/reuse", editJSON(t, m), headers); got.Code != 400 {
			t.Errorf("invalid %s = %d, want 400", k, got.Code)
		}
		m[k] = choices[k]
	}
}

// Only active shares can be edited, and an edit cannot describe a different audio file.
func TestEditShareRestrictions(t *testing.T) {
	s, store, _ := newTestServer(t)
	defer s.Close()
	h := s.Handler()
	headers := adminHeaders(map[string]string{"Content-Type": "application/json"})
	m := testMetadata()
	m.Mode, m.ClipStartMs, m.ClipEndMs = "clip", 100, 3000
	a := publish(t, store, m, "edit-clip")
	path := "/api/shares/" + a.ID + "/edit"
	before := decode[editorSnapshot](t, do(h, "GET", path, nil, headers), 200)
	for name, mutate := range map[string]func(*Metadata){
		"identity": func(m *Metadata) { m.TrackID = "wrong" },
		"account":  func(m *Metadata) { m.AccountID = "other" },
		"duration": func(m *Metadata) { m.DurationMs++ },
		"clip":     func(m *Metadata) { m.ClipStartMs++ },
		"mode":     func(m *Metadata) { m.Mode = "full" },
		"remote":   func(m *Metadata) { m.AudioURL = "https://example.invalid/source" },
		"title":    func(m *Metadata) { m.Title = "" },
	} {
		modified := m
		mutate(&modified)
		body := editJSON(t, map[string]any{"revision": before.Revision, "metadata": modified})
		if got := do(h, "PUT", path, body, headers); got.Code != 400 {
			t.Errorf("%s edit = %d, want 400", name, got.Code)
		}
	}
	b := publish(t, store, m, "edit-expiry")
	draft := createShare(t, h, m, "edit-draft")
	if _, err := store.Revoke(a.ID); err != nil {
		t.Fatal(err)
	}
	body := editJSON(t, map[string]any{"revision": before.Revision, "metadata": m})
	for _, tc := range []struct {
		id     string
		status int
	}{{draft.ID, 409}, {a.ID, 410}, {b.ID, 410}} {
		if tc.id == b.ID {
			store.now = func() time.Time { return b.ExpiresAt }
		}
		for _, method := range []string{"GET", "PUT"} {
			if got := do(h, method, "/api/shares/"+tc.id+"/edit", body, headers); got.Code != tc.status {
				t.Errorf("%s edit of %s = %d, want %d", method, tc.id, got.Code, tc.status)
			}
		}
	}
}

// Edit accepts one bounded JSON object, not raw byte arrays or oversized metadata hidden in a cover envelope.
func TestEditRequestLimits(t *testing.T) {
	s, store, _ := newTestServer(t)
	defer s.Close()
	h := s.Handler()
	share := publish(t, store, testMetadata(), "edit-limits")
	path := "/api/shares/" + share.ID + "/edit"
	headers := adminHeaders(map[string]string{"Content-Type": "application/json"})
	before := decode[editorSnapshot](t, do(h, "GET", path, nil, headers), 200)
	var pixels []int
	for _, b := range testPNG(t) {
		pixels = append(pixels, int(b))
	}
	m := before.Metadata
	m.Title = "unauthorized change"
	tooBig := map[string]any{"mode": "full", "title": "large", "padding": strings.Repeat("a", maxMetadataBytes)}
	for _, tc := range []struct {
		body   any
		status int
	}{
		{map[string]any{"metadata": m}, 400},
		{map[string]any{"revision": before.Revision, "metadata": tooBig}, 413},
		{map[string]any{"revision": before.Revision, "metadata": m, "cover": pixels}, 400},
	} {
		if got := do(h, "PUT", path, editJSON(t, tc.body), headers); got.Code != tc.status {
			t.Errorf("bad request = %d, want %d", got.Code, tc.status)
		}
	}
	after := decode[editorSnapshot](t, do(h, "GET", path, nil, headers), 200)
	if after.Revision != before.Revision || after.HasCover || after.Metadata.Title != before.Metadata.Title {
		t.Fatal("invalid edit changed the published share")
	}
}
