package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// An address being tested must not change where publishing and My Shares send requests.
func (a *app) shareAddress() string {
	if a.shareAddressDraft != nil {
		return *a.shareAddressDraft
	}
	return a.settings.ShareServerURL
}

func (a *app) editShareAddress(address string) {
	if shareTokenKey(address) != shareTokenKey(a.shareAddress()) {
		a.shareTokenEpoch++
		a.shareTokenDraft, a.shareTokenKey = "", ""
		a.shareTokenSaved, a.shareSettingsStatus = false, ""
		a.shareTestStatus = ""
	}
	a.shareAddressDraft = &address
	a.shareAddressStatus = ""
	bump(a.settingEditsRev)
}

func (a *app) saveShareAddress() {
	normalized, err := normalizeShareServerURL(a.shareAddress())
	if err != nil {
		a.shareAddressStatus = T("Enter a valid HTTPS share address")
		bump(a.settingEditsRev)
		return
	}
	if a.settings.ShareServerURL != normalized {
		a.shareList, a.shareListError = nil, ""
	}
	a.settings.ShareServerURL = normalized
	a.shareAddressDraft = nil
	a.shareAddressStatus = T("Share address saved")
	a.changed()
}

// saveAndVerifyShareService 合并「保存地址 + 安全存令牌 + 测试连接」为一步操作。
func (a *app) saveAndVerifyShareService() {
	if a.shareTokenSaving || a.shareTesting {
		return
	}
	normalized, err := normalizeShareServerURL(a.shareAddress())
	if err != nil {
		a.shareAddressStatus = T("Enter a valid HTTPS share address")
		a.shareTestStatus = a.shareAddressStatus
		bump(a.settingEditsRev)
		return
	}
	if a.settings.ShareServerURL != normalized {
		a.shareList, a.shareListError = nil, ""
	}
	a.settings.ShareServerURL = normalized
	a.shareAddressDraft = nil
	a.shareAddressStatus = T("Share address saved")
	a.changed()

	token := strings.TrimSpace(a.shareTokenDraft)
	if token == "" {
		a.testShareConnection()
		return
	}
	key := shareTokenKey(normalized)
	a.shareTokenEpoch++
	epoch := a.shareTokenEpoch
	a.shareTokenSaving = true
	a.shareTesting = true
	a.shareSettingsStatus = T("Saving token…")
	a.shareTestStatus = T("Testing…")
	bump(a.settingsRev)
	go func() {
		saveErr := saveShareServiceToken(normalized, token)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		status := probeShareConnection(ctx, normalized, token)
		a.post(func() {
			defer bump(a.settingsRev)
			a.shareTokenSaving = false
			a.shareTesting = false
			if a.shareTokenEpoch != epoch || key != shareTokenKey(a.shareAddress()) {
				return
			}
			switch {
			case saveErr == nil:
				delete(a.shareTokenTemp, key)
				a.shareTokenSaved = true
				a.shareTokenDraft = ""
				a.shareSettingsStatus = T("Token saved securely")
			case errors.Is(saveErr, errors.ErrUnsupported):
				if a.shareTokenTemp == nil {
					a.shareTokenTemp = make(map[string]string)
				}
				a.shareTokenTemp[key] = token
				a.shareTokenSaved = true
				a.shareTokenDraft = ""
				a.shareSettingsStatus = T("Credential store unavailable; token is kept for this session only")
			default:
				a.shareSettingsStatus = T("Could not save token")
			}
			a.shareTestStatus = status
		})
	}()
}

// Probe only once on entering the token row or finishing an address edit, not on each keystroke.
func (a *app) checkShareToken() {
	key := shareTokenKey(a.shareAddress())
	if key == "" || key == a.shareTokenKey || a.shareTokenSaving {
		return
	}
	a.shareTokenKey = key
	if a.shareTokenTemp[key] != "" {
		a.shareTokenSaved = true
		a.shareSettingsStatus = T("Credential store unavailable; token is kept for this session only")
		return
	}
	a.shareTokenSaved = false
	a.shareSettingsStatus = T("Checking saved token…")
	epoch, get := a.shareTokenEpoch, getShareServiceSecret
	go func() {
		value, err := get(key)
		saved := err == nil && strings.TrimSpace(string(value)) != ""
		a.post(func() {
			if epoch != a.shareTokenEpoch || key != shareTokenKey(a.shareAddress()) {
				return
			}
			a.shareTokenSaved = saved
			switch {
			case saved:
				a.shareSettingsStatus = T("Token saved securely")
			case err == nil || missingShareToken(err) || errors.Is(err, errors.ErrUnsupported):
				a.shareSettingsStatus = T("No token saved for this address")
			default:
				a.shareSettingsStatus = T("Could not read saved token")
			}
			bump(a.settingEditsRev)
		})
	}()
}

func missingShareToken(err error) bool {
	return errors.Is(err, mygo.ErrSecretNotFound) || errors.Is(err, os.ErrNotExist)
}

func (a *app) testShareConnection() {
	if a.shareTokenSaving || a.shareTesting {
		return
	}
	origin, err := normalizeShareServerURL(a.shareAddress())
	if err != nil {
		a.shareTestStatus = T("Enter a valid HTTPS share address")
		bump(a.settingEditsRev)
		return
	}
	key := shareTokenKey(origin)
	token := strings.TrimSpace(a.shareTokenDraft)
	if token == "" {
		token = a.shareTokenTemp[key]
	}
	a.shareTesting = true
	a.shareTestStatus = T("Testing…")
	bump(a.settingsRev)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		status := probeShareConnection(ctx, origin, token)
		a.post(func() {
			a.shareTesting = false
			// Editing either field or replacing the credential invalidates this result.
			if key == shareTokenKey(a.shareAddress()) && a.shareTestStatus != "" {
				a.shareTestStatus = status
			}
			bump(a.settingsRev)
		})
	}()
}

// Check the public endpoint before sending a token to the authenticated, read-only endpoint.
// Never echo error bodies, raw network or credential-store errors into the settings UI.
func probeShareConnection(ctx context.Context, origin, token string) string {
	client := *defaultShareHTTPClient()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/healthz", nil)
	if err != nil {
		return T("Enter a valid HTTPS share address")
	}
	res, err := client.Do(req)
	if err != nil {
		return shareConnectionFailure(err)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 64))
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Tf("Share service returned HTTP %d", res.StatusCode)
	}
	if err != nil || strings.TrimSpace(string(body)) != "ok" {
		return T("Unexpected share service response")
	}
	if token == "" {
		stored, err := getShareServiceSecret(shareTokenKey(origin))
		if err != nil && !missingShareToken(err) && !errors.Is(err, errors.ErrUnsupported) {
			return T("Could not read saved token")
		}
		token = strings.TrimSpace(string(stored))
		if err != nil || token == "" {
			return T("Share service is reachable. Enter a token to check access.")
		}
	}
	service, err := newShareClient(origin, token, &client)
	if err != nil {
		return T("Enter a valid share address and token")
	}
	shares, err := service.list(ctx)
	if err != nil {
		return shareConnectionFailure(err)
	}
	if shares == nil {
		return T("Unexpected share service response")
	}
	return T("Share service connected and token accepted")
}

func shareConnectionFailure(err error) string {
	var api *shareServiceError
	var transport *url.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return T("Share service connection timed out")
	case errors.As(err, &api):
		switch api.Status {
		case http.StatusUnauthorized:
			return T("Share service rejected the token")
		case http.StatusForbidden:
			return T("Share service denied access")
		}
		return Tf("Share service returned HTTP %d", api.Status)
	case errors.As(err, &transport):
		return T("Could not connect to share service")
	default:
		return T("Unexpected share service response")
	}
}
