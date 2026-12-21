package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func shareSettingsTester(a *app) *ui.Tester {
	a.settingsQuery = "Share Service"
	tt := ui.NewTester(a.settingsView, 960, 740)
	tt.Frame()
	return tt
}

// Saving stayed disabled after typing, and removal gave no feedback until the credential store replied.
func TestShareTokenSingleClick(t *testing.T) {
	oldGet, oldSet, oldDelete := getShareServiceSecret, setShareServiceSecret, deleteShareServiceSecret
	defer func() {
		getShareServiceSecret, setShareServiceSecret, deleteShareServiceSecret = oldGet, oldSet, oldDelete
	}()
	a := newTestApp()
	a.settings.ShareServerURL = "https://one.example"
	a.sharing = &shareDraft{onlineID: "active"}
	posted := posts(a)
	key := shareTokenKey(a.settings.ShareServerURL)
	stored := map[string]string{"other": "untouched"}
	getShareServiceSecret = func(string) ([]byte, error) { return nil, mygo.ErrSecretNotFound }
	setShareServiceSecret = func(k string, v []byte) error { stored[k] = string(v); return nil }
	deleteShareServiceSecret = func(k string) error { delete(stored, k); return nil }
	tt := shareSettingsTester(a)
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Token")
	tt.Type(" draft ")
	clickSettingRole(t, tt, ui.RoleButton, "Save Token Securely")
	if !a.shareTokenSaving || a.shareSettingsStatus == "" || !tt.HasText(a.shareSettingsStatus) {
		t.Fatal("typing followed by one click did not show saving progress")
	}
	until(t, posted, func() bool { return !a.shareTokenSaving })
	tt.Frame()
	if stored[key] != "draft" || a.shareTokenDraft != "" || !tt.HasText(a.shareSettingsStatus) {
		t.Fatal("save did not update the current credential and clear the field")
	}
	before := a.shareSettingsStatus
	clickSettingRole(t, tt, ui.RoleButton, "Remove Saved Token")
	if !a.shareTokenSaving || before == a.shareSettingsStatus || !tt.HasText(a.shareSettingsStatus) {
		t.Fatal("removal gave no immediate feedback")
	}
	until(t, posted, func() bool { return !a.shareTokenSaving })
	tt.Frame()
	if len(stored) != 1 || stored["other"] != "untouched" || a.sharing.onlineID != "active" || !tt.HasText(a.shareSettingsStatus) {
		t.Fatal("removal must only affect the current local credential")
	}
	if b, ok := tt.AccessByRole(ui.RoleButton, "Remove Saved Token"); !ok || !b.Disabled {
		t.Fatal("removal stayed enabled after removing the token")
	}
}

// An old credential lookup must not enable removal or carry the typed token over to another address.
func TestShareTokenAddressSwitch(t *testing.T) {
	oldGet := getShareServiceSecret
	defer func() { getShareServiceSecret = oldGet }()
	a := newTestApp()
	a.settings.ShareServerURL = "https://one.example"
	posted := posts(a)
	first := shareTokenKey(a.settings.ShareServerURL)
	getShareServiceSecret = func(key string) ([]byte, error) {
		if key == first {
			return []byte("stored"), nil
		}
		return nil, mygo.ErrSecretNotFound
	}
	tt := shareSettingsTester(a)
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Token")
	tt.Type("private")
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Address")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("https://two.example/")
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Token")
	if a.shareTokenDraft != "" || a.settings.ShareServerURL != "https://one.example" {
		t.Fatal("editing the server carried over a token or changed the configured server")
	}
	runPost(t, posted)
	runPost(t, posted)
	tt.Frame()
	if b, ok := tt.AccessByRole(ui.RoleButton, "Remove Saved Token"); !ok || !b.Disabled || a.shareSettingsStatus == "" {
		t.Fatal("old credential lookup enabled removal for an unconfigured server")
	}
	clickSettingRole(t, tt, ui.RoleButton, "Save Address")
	if a.settings.ShareServerURL != "https://two.example" {
		t.Fatal("Save Address did not commit the normalized address")
	}
}

// A session-only token can be removed when the OS has no credential service.
func TestShareTokenSessionRemoval(t *testing.T) {
	oldGet, oldSet, oldDelete := getShareServiceSecret, setShareServiceSecret, deleteShareServiceSecret
	defer func() {
		getShareServiceSecret, setShareServiceSecret, deleteShareServiceSecret = oldGet, oldSet, oldDelete
	}()
	getShareServiceSecret = func(string) ([]byte, error) { return nil, errors.ErrUnsupported }
	setShareServiceSecret = func(string, []byte) error { return errors.ErrUnsupported }
	deleteShareServiceSecret = func(string) error { return errors.ErrUnsupported }
	a := newTestApp()
	a.settings.ShareServerURL = "https://one.example"
	key := shareTokenKey(a.settings.ShareServerURL)
	a.shareTokenTemp = map[string]string{"other": "untouched"}
	posted := posts(a)
	tt := shareSettingsTester(a)
	runPost(t, posted)
	tt.Frame()
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Token")
	tt.Type("session")
	clickSettingRole(t, tt, ui.RoleButton, "Save Token Securely")
	until(t, posted, func() bool { return !a.shareTokenSaving })
	tt.Frame()
	if a.shareTokenTemp[key] != "session" || a.shareTokenDraft != "" {
		t.Fatalf("credential store fallback did not keep a session token (active=%v, saved=%v, state=%s)", a.shareTokenSaving, a.shareTokenSaved, a.shareSettingsStatus)
	}
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Address")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("https://two.example")
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Token")
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Address")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(a.settings.ShareServerURL)
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Token")
	if b, ok := tt.AccessByRole(ui.RoleButton, "Remove Saved Token"); !ok || b.Disabled {
		t.Fatal("returning to a session token did not enable its removal")
	}
	clickSettingRole(t, tt, ui.RoleButton, "Remove Saved Token")
	until(t, posted, func() bool { return !a.shareTokenSaving })
	tt.Frame()
	if len(a.shareTokenTemp) != 1 || a.shareTokenTemp["other"] != "untouched" || a.shareTokenSaved {
		t.Fatal("session-only token removal affected the wrong address or failed")
	}
}

func shareProbeResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

// Checking a draft never saves it, and changing the address switches to that address's own token.
func TestShareConnectionDraft(t *testing.T) {
	oldGet, oldSet, oldHTTP := getShareServiceSecret, setShareServiceSecret, defaultShareHTTPClient
	defer func() {
		getShareServiceSecret, setShareServiceSecret, defaultShareHTTPClient = oldGet, oldSet, oldHTTP
	}()
	const one, two = "https://one.example", "https://two.example"
	getShareServiceSecret = func(key string) ([]byte, error) {
		if key == shareTokenKey(two) {
			return []byte("two"), nil
		}
		return []byte("one"), nil
	}
	setShareServiceSecret = func(string, []byte) error { t.Error("connection test wrote a token"); return nil }
	var calls []string
	defaultShareHTTPClient = func() *http.Client {
		return &http.Client{Transport: shareRoundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls = append(calls, req.URL.String())
			if req.Method != http.MethodGet {
				t.Error("connection test used a mutating method")
			}
			if req.URL.Path == "/healthz" {
				if req.Header.Get("Authorization") != "" {
					t.Error("public health check received a token")
				}
				return shareProbeResponse(200, "ok\n"), nil
			}
			want := map[string]string{"one.example": "Bearer draft", "two.example": "Bearer two"}[req.URL.Host]
			if want == "" || req.Header.Get("Authorization") != want || req.Header.Get("Origin") != "https://"+req.URL.Host {
				t.Error("wrong token or origin for service")
			}
			return shareProbeResponse(200, `{"shares":[]}`), nil
		})}
	}
	a := newTestApp()
	a.settings.ShareServerURL = one
	posted := posts(a)
	tt := shareSettingsTester(a)
	runPost(t, posted)
	tt.Frame()
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Token")
	tt.Type(" draft ")
	clickSettingRole(t, tt, ui.RoleButton, "Test Share Connection")
	if !a.shareTesting || !tt.HasText(a.shareTestStatus) {
		t.Fatal("connection check did not show immediate feedback")
	}
	until(t, posted, func() bool { return !a.shareTesting })
	tt.Frame()
	if strings.TrimSpace(a.shareTokenDraft) != "draft" || len(a.shareTokenTemp) != 0 {
		t.Fatal("checking a token changed its draft or session")
	}
	clickSettingRole(t, tt, ui.RoleTextField, "Share Service Address")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(two)
	clickSettingRole(t, tt, ui.RoleButton, "Test Share Connection")
	until(t, posted, func() bool { return !a.shareTesting && a.shareTokenSaved })
	tt.Frame()
	if a.settings.ShareServerURL != one || strings.Join(calls, " ") != one+"/healthz "+one+"/api/shares "+two+"/healthz "+two+"/api/shares" {
		t.Fatal("checking the draft saved the address or missed a health or permissions check")
	}
}

// A connection test distinguishes permissions from availability without following redirects or echoing secrets.
func TestShareConnectionFailures(t *testing.T) {
	oldGet, oldHTTP := getShareServiceSecret, defaultShareHTTPClient
	defer func() { getShareServiceSecret, defaultShareHTTPClient = oldGet, oldHTTP }()
	getShareServiceSecret = func(string) ([]byte, error) { return nil, mygo.ErrSecretNotFound }
	seen := make(map[string]string)
	for _, tc := range []struct {
		name  string
		code  int
		body  string
		calls int
	}{
		{"no token", 200, "ok", 1},
		{"wrong service", 200, "<html>", 1},
		{"unavailable", 503, "private", 1},
		{"timeout", 0, "", 1},
		{"unauthorized", 401, `{"error":"private"}`, 2},
		{"forbidden", 403, `{"error":"private"}`, 2},
		{"redirect", 307, "", 2},
		{"success", 200, `{"shares":[]}`, 2},
	} {
		calls := 0
		defaultShareHTTPClient = func() *http.Client {
			return &http.Client{Transport: shareRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "one.example" {
					t.Fatal("followed a redirect with a share credential")
				}
				if tc.calls == 2 && calls == 1 {
					return shareProbeResponse(200, "ok"), nil
				}
				if tc.code == 0 {
					return nil, context.DeadlineExceeded
				}
				res := shareProbeResponse(tc.code, tc.body)
				res.Header.Set("Location", "https://sub.one.example/other")
				return res, nil
			})}
		}
		token := "private"
		if tc.name == "no token" {
			token = ""
		}
		status := probeShareConnection(t.Context(), "https://one.example", token)
		if status == "" || strings.Contains(status, "private") || calls != tc.calls {
			t.Errorf("%s: unsafe or missing result, or unexpected request count (%d)", tc.name, calls)
		}
		if previous, duplicate := seen[status]; duplicate {
			t.Errorf("%s and %s gave indistinguishable feedback", previous, tc.name)
		}
		seen[status] = tc.name
	}
}

// With MM_FRAMES set, inspect the connection feedback beside the local credential actions.
func TestShareConnectionFrame(t *testing.T) {
	dir := framesDir(t)
	old := getShareServiceSecret
	defer func() { getShareServiceSecret = old }()
	getShareServiceSecret = func(string) ([]byte, error) { return nil, mygo.ErrSecretNotFound }
	a := newTestApp()
	a.settings.ShareServerURL = "https://one.example"
	a.shareTestStatus = T("Share service is reachable. Enter a token to check access.")
	posted := posts(a)
	tt := shareSettingsTester(a)
	until(t, posted, func() bool { return a.shareSettingsStatus == T("No token saved for this address") })
	tt.Resize(780, 580)
	settled(tt)
	saveFrame(t, dir, "share-connection.png", tt.Image())
}
