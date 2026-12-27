package app

import (
	"context"
	"errors"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) onlineShareSettings(p palette, row settingsRow, block settingsBlock) {
	row(T("Share Service Address"), T("Your self-hosted HTTPS address. Local HTTP is allowed for localhost."), func() {
		ui.Column().Style(s.Width(320), s.MaxWidth(s.Percent(100)), s.Gap(6)).Children(func() {
			address := ui.NewSignal(a.shareAddress())
			in := ui.TextInput(address).Placeholder("https://share.example.com").Key("share-server-url").
				Label(T("Share Service Address")).Style(s.FontSize(13)).Disabled(a.shareTokenSaving)
			in.OnChange(func() { a.editShareAddress(address.Peek()) })
			in.OnFocusLeave(func() {
				a.checkShareToken()
				bump(a.settingEditsRev)
			})
			ui.Button(T("Save Address")).Key("save-share-server").Disabled(a.shareTokenSaving).OnClick(a.saveShareAddress)
			ui.Dynamic(func() {
				a.settingEditsRev.Get()
				if a.shareAddressStatus != "" {
					ui.Text(a.shareAddressStatus).Style(s.FontSize(11.5), s.TextColor(p.muted))
				}
			})
		})
	})
	row(T("Share Service Token"), T("Stored in the operating system credential store, not settings.json."), func() {
		ui.Column().Style(s.Width(320), s.MaxWidth(s.Percent(100)), s.Gap(6)).Children(func() {
			a.checkShareToken()
			ui.DynamicOn(func() uint64 { a.settingEditsRev.Get(); return a.shareTokenEpoch }, func(uint64) {
				draftInput(&a.shareTokenDraft).
					OnChange(func() {
						a.shareTestStatus = ""
						bump(a.settingEditsRev)
					}).
					Password(true).Key("share-service-token").
					Label(T("Share Service Token")).Style(s.FontSize(13)).Disabled(a.shareTokenSaving)
			})
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button(T("Save Token Securely")).Key("save-share-token").
					Disabled(func() bool {
						a.settingEditsRev.Get()
						return a.shareTokenSaving || strings.TrimSpace(a.shareTokenDraft) == "" || shareTokenKey(a.shareAddress()) == ""
					}).OnClick(a.saveShareServiceToken)
				ui.Button(T("Remove Saved Token")).Key("remove-share-token").
					Disabled(func() bool {
						a.settingEditsRev.Get()
						return a.shareTokenSaving || !a.shareTokenSaved
					}).OnClick(a.removeShareServiceToken)
			})
			ui.Text(func() string {
				a.settingEditsRev.Get()
				return a.shareSettingsStatus
			}).Style(s.FontSize(11.5), s.TextColor(p.muted), s.LineHeight(1.4))
			ui.Row().Style(s.Gap(8), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ui.PrimaryButton(T("Save and Verify")).Key("save-verify-share").
					Disabled(a.shareTokenSaving || a.shareTesting).OnClick(a.saveAndVerifyShareService)
				ui.Button(T("Test Share Connection")).Key("test-share-connection").
					Disabled(a.shareTokenSaving || a.shareTesting).OnClick(a.testShareConnection)
				ui.Text(func() string {
					a.settingEditsRev.Get()
					return a.shareTestStatus
				}).Style(s.FontSize(11.5), s.Shrink(1), s.MinWidth(0), s.TextColor(p.muted), s.LineHeight(1.4))
			})
			ui.Text(T("Removing the token only affects this device. Existing links stay active.")).Style(s.FontSize(11.5), s.TextColor(p.muted), s.LineHeight(1.4))
		})
	})
	block(T("My Shares"), func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Row().Style(s.MinHeight(36), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(T("Shares on the configured service")).Style(s.FontSize(12.5), s.TextColor(p.muted))
				ui.Spacer()
				if hasInactiveShares(a.shareList) {
					ui.Button(T("Clean Up")).Key("cleanup-shares").Disabled(a.shareListLoading).OnClick(func() {
						a.cleanupInactiveShares()
					})
				}
				ui.Button(T("Refresh")).Key("refresh-shares").Disabled(a.shareListLoading).OnClick(func() {
					a.loadShareList()
				})
			})
			if a.shareListLoading {
				ui.Text(T("Loading shares…")).Style(s.FontSize(12), s.TextColor(p.muted))
			}
			if a.shareListError != "" {
				ui.Text(a.shareListError).Style(s.FontSize(12), s.TextColor(p.muted))
			}
			if !a.shareListLoading && a.shareListError == "" && len(a.shareList) == 0 {
				ui.Text(T("No online shares yet")).Style(s.FontSize(12), s.TextColor(p.muted))
			}
			for _, share := range a.shareList {
				item := share
				ui.Row().Key(item.ID).Style(s.MinHeight(42), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(item.Title).Style(s.FontSize(13), s.FontWeight(500), s.SingleLine(true))
						detail := item.Artists
						if detail != "" {
							detail += " · "
						}
						detail += shareStatusLabel(item.Status)
						ui.Text(detail).Style(s.FontSize(11.5), s.TextColor(p.muted), s.SingleLine(true))
					})
					if item.Status == "ready" && item.URL != "" {
						ui.Button(T("Edit")).Key("edit").Label(T("Edit") + " " + item.Title).Disabled(a.shareListLoading).OnClick(func() { a.editListedShare(item) })
					}
					if item.URL != "" {
						ui.Button(T("Copy Link")).Key("copy").OnClick(func() {
							if err := copyText(item.URL); err != nil {
								a.toast = T("Could not copy link")
							} else {
								a.toast = T("Link copied")
							}
						})
					}
					if item.Status != "revoked" && item.Status != "expired" && item.Status != "failed" {
						ui.Button(T("Revoke")).Key("revoke").Tooltip(T("Stop sharing")).OnClick(func() {
							a.revokeShare(item.ID)
						})
					}
					ui.Button(T("Delete")).Key("delete").Label(T("Delete") + " " + item.Title).Tooltip(T("Delete share")).OnClick(func() {
						a.deleteShare(item.ID)
					})
				})
			}
		})
	})
}

func (a *app) saveShareServiceToken() {
	if a.shareTokenSaving {
		return
	}
	serverURL, token := a.shareAddress(), strings.TrimSpace(a.shareTokenDraft)
	key := shareTokenKey(serverURL)
	if key == "" || token == "" {
		a.shareSettingsStatus = T("Enter a valid share address and token")
		return
	}
	a.shareTestStatus = ""
	a.shareTokenEpoch++
	epoch := a.shareTokenEpoch
	a.shareTokenSaving = true
	a.shareSettingsStatus = T("Saving token…")
	bump(a.settingsRev)
	go func() {
		err := saveShareServiceToken(serverURL, token)
		a.post(func() {
			defer bump(a.settingsRev)
			a.shareTokenSaving = false
			if a.shareTokenEpoch != epoch || key != shareTokenKey(a.shareAddress()) {
				return
			}
			if err == nil {
				delete(a.shareTokenTemp, key)
				a.shareTokenSaved = true
				a.shareTokenDraft = ""
				a.shareSettingsStatus = T("Token saved securely")
				return
			}
			if errors.Is(err, errors.ErrUnsupported) {
				if a.shareTokenTemp == nil {
					a.shareTokenTemp = make(map[string]string)
				}
				a.shareTokenTemp[key] = token
				a.shareTokenSaved = true
				a.shareTokenDraft = ""
				a.shareSettingsStatus = T("Credential store unavailable; token is kept for this session only")
				return
			}
			a.shareSettingsStatus = T("Could not save token")
		})
	}()
}

func (a *app) removeShareServiceToken() {
	key := shareTokenKey(a.shareAddress())
	if key == "" {
		a.shareSettingsStatus = T("Enter a valid share address")
		return
	}
	if a.shareTokenSaving || !a.shareTokenSaved || key != a.shareTokenKey {
		return
	}
	a.shareTestStatus = ""
	a.shareTokenEpoch++
	epoch := a.shareTokenEpoch
	a.shareTokenSaving = true
	a.shareSettingsStatus = T("Removing token…")
	bump(a.settingsRev)
	go func() {
		err := deleteShareServiceSecret(key)
		a.post(func() {
			defer bump(a.settingsRev)
			a.shareTokenSaving = false
			if a.shareTokenEpoch != epoch || key != shareTokenKey(a.shareAddress()) {
				return
			}
			sessionOnly := a.shareTokenTemp[key] != "" && errors.Is(err, errors.ErrUnsupported)
			if err != nil && !sessionOnly && !missingShareToken(err) {
				a.shareSettingsStatus = T("Could not remove token")
				return
			}
			delete(a.shareTokenTemp, key)
			a.shareTokenSaved = false
			a.shareSettingsStatus = T("Saved token removed")
		})
	}()
}

func (a *app) loadShareList() {
	if a.shareListLoading {
		return
	}
	a.shareListLoading, a.shareListError = true, ""
	bump(a.settingsRev)
	serverURL := a.settings.ShareServerURL
	client, clientErr := a.shareClientForSettings()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := clientErr
		var shares []shareListItem
		if err == nil {
			shares, err = client.list(ctx)
		}
		a.post(func() {
			defer bump(a.settingsRev)
			a.shareListLoading = false
			if a.settings.ShareServerURL != serverURL {
				return
			}
			if err != nil {
				a.shareListError = T("Could not load shares") + ": " + err.Error()
				return
			}
			if normalize, normalizeErr := normalizeShareServerURL(serverURL); normalizeErr != nil || normalize != a.settings.ShareServerURL {
				return
			}
			a.shareList = shares
		})
	}()
}

func (a *app) revokeShare(id string) {
	if id == "" {
		return
	}
	client, clientErr := a.shareClientForSettings()
	serverURL := a.settings.ShareServerURL
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := clientErr
		if err == nil {
			err = client.revoke(ctx, id)
		}
		a.post(func() {
			defer bump(a.settingsRev)
			if a.settings.ShareServerURL != serverURL {
				return
			}
			if err != nil {
				a.shareListError = T("Could not revoke share") + ": " + err.Error()
				return
			}
			a.clearDraftOnlineShare(id)
			a.toast = T("Share stopped")
			a.loadShareList()
		})
	}()
}

func (a *app) deleteShare(id string) {
	if id == "" {
		return
	}
	client, clientErr := a.shareClientForSettings()
	serverURL := a.settings.ShareServerURL
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := clientErr
		if err == nil {
			err = client.deleteShare(ctx, id)
		}
		a.post(func() {
			defer bump(a.settingsRev)
			if a.settings.ShareServerURL != serverURL {
				return
			}
			if err != nil {
				a.shareListError = T("Could not delete share") + ": " + err.Error()
				return
			}
			a.clearDraftOnlineShare(id)
			filtered := make([]shareListItem, 0, len(a.shareList))
			for _, item := range a.shareList {
				if item.ID != id {
					filtered = append(filtered, item)
				}
			}
			a.shareList = filtered
			a.toast = T("Share deleted")
			a.loadShareList()
		})
	}()
}

func (a *app) cleanupInactiveShares() {
	client, clientErr := a.shareClientForSettings()
	serverURL := a.settings.ShareServerURL
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := clientErr
		removed := 0
		if err == nil {
			removed, err = client.cleanupInactive(ctx)
		}
		a.post(func() {
			defer bump(a.settingsRev)
			if a.settings.ShareServerURL != serverURL {
				return
			}
			if err != nil {
				a.shareListError = T("Could not clean up shares") + ": " + err.Error()
				return
			}
			if removed > 0 {
				a.toast = Tf("Cleaned up %d inactive shares", removed)
			} else {
				a.toast = T("No inactive shares to clean")
			}
			a.loadShareList()
		})
	}()
}

func (a *app) clearDraftOnlineShare(id string) {
	if draft := a.sharing; draft != nil && draft.onlineID == id {
		draft.onlineURL = ""
		draft.onlineID = ""
		draft.onlinePublishedSnapshot = ""
		draft.onlineRequestKey = ""
		draft.status = ""
		a.shareChanged(draft)
	}
}

func hasInactiveShares(shares []shareListItem) bool {
	for _, item := range shares {
		if item.Status == "revoked" || item.Status == "expired" || item.Status == "failed" {
			return true
		}
	}
	return false
}

func shareStatusLabel(status string) string {
	switch status {
	case "awaiting_upload":
		return T("Waiting for audio")
	case "fetching":
		return T("Fetching")
	case "uploading":
		return T("Uploading")
	case "processing":
		return T("Preparing")
	case "ready":
		return T("Available")
	case "failed":
		return T("Failed")
	case "expired":
		return T("Expired")
	case "revoked":
		return T("Revoked")
	default:
		return status
	}
}
