package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseVersionAcceptsQuadAndLegacyFormats(t *testing.T) {
	// Checks that Vx.y.z.q, vx.y.z.q, x.y.z.q, and legacy x.y.z-a.b.c parse to the expected quad version.
	cases := []struct {
		in   string
		want string
	}{
		{"V1.0.9.20", "1.0.9.20"},
		{"v1.0.9.21", "1.0.9.21"},
		{"1.2.3.4", "1.2.3.4"},
		{"1.0.9-0.0.20", "1.0.9.20"},
	}
	for _, tc := range cases {
		got, err := parseVersion(tc.in)
		if err != nil {
			t.Fatalf("parseVersion(%q) unexpected error: %v", tc.in, err)
		}
		if got.String() != tc.want {
			t.Fatalf("parseVersion(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestBumpVersionSegments(t *testing.T) {
	// Checks that bumping each segment increments it and resets lower segments.
	base := quadVersion{1, 0, 9, 20}
	cases := []struct {
		part string
		want string
	}{
		{"build", "1.0.9.21"},
		{"patch", "1.0.10.0"},
		{"minor", "1.1.0.0"},
		{"major", "2.0.0.0"},
	}
	for _, tc := range cases {
		got, err := base.bump(tc.part)
		if err != nil {
			t.Fatalf("bump(%q) unexpected error: %v", tc.part, err)
		}
		if got.String() != tc.want {
			t.Fatalf("bump(%q) = %s, want %s", tc.part, got, tc.want)
		}
	}
}

func TestUpdateReleaseFilePreservesOtherFields(t *testing.T) {
	// Checks that updating version keeps other release.json fields intact.
	dir := t.TempDir()
	path := filepath.Join(dir, "release.json")
	orig := `{
  "version": "1.0.9-0.0.20",
  "upstreamVersion": "0.1.27",
  "repository": "Xeubad/oh-mygo-music"
}
`
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	cur, next, err := updateReleaseFile(path, func(c quadVersion) (quadVersion, error) {
		return c.bump("build")
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if cur.String() != "1.0.9.20" || next.String() != "1.0.9.21" {
		t.Fatalf("got %s -> %s, want 1.0.9.20 -> 1.0.9.21", cur, next)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wantSub := `"version": "1.0.9.21"`
	if !contains(string(got), wantSub) || !contains(string(got), `"upstreamVersion": "0.1.27"`) {
		t.Fatalf("unexpected release.json content:\n%s", string(got))
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexString(s, sub) >= 0)
}

func indexString(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
