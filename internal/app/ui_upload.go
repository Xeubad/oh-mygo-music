package app

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// 导出前确认和导出后补投共用预览。重试只预选失败项，成功和未核对的目标不能再选。
func (a *app) uploadAskDialog(c *ui.Context) {
	ask := a.uploadAsk
	if ask == nil {
		return
	}
	if ask.upload != nil && (ask.upload.task.removed || ask.upload.task.state == backgroundTaskRunning) {
		a.uploadAsk = nil
		return
	}
	if ask.review != nil {
		a.uploadReviewDialog(c, ask)
		return
	}
	p := a.pal
	open := true
	width, height := c.Size()
	ui.DialogBase(c.Key("upload-ask"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.45))
		panel.Width(min(510, width-32)).Padding(18, 20).Gap(12).Radius(16).Background(p.bg).Border(1, p.hairline).TextColor(p.text)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("Review public posts")).FontSize(18).FontWeight(700).Grow(1)
			if ui.Button(c.Key("presets"), T("Accounts & Upload")).FontSize(12).Clicked() {
				a.openUploadSettings()
			}
		})
		ui.Text(c, stageVideoUploadTitle(ask.track)).FontSize(13).TextColor(p.muted).SingleLine()
		if ask.upload != nil {
			ui.Row(c).AlignItems(ui.Center).Gap(12).Wrap().Children(func() {
				ui.Text(c, T("Upload to")).FontSize(12.5).TextColor(p.muted)
				for _, p := range uploadPlatforms {
					if r := ask.upload.results[p.id]; r != nil && !r.retryable() {
						continue
					}
					checked := uploadTargetChosen(ask.targets, p.id)
					if ui.Checkbox(c.Key("ask-"+p.id), &checked, T(p.name)).Clicked() {
						ask.targets = toggleUploadTarget(ask.targets, p.id)
					}
				}
			})
		}
		valid := len(ask.targets) > 0
		if !valid {
			ui.Text(c, T("Choose where to publish")).FontSize(13).TextColor(p.muted)
		} else {
			posts := a.uploadPostsFor(ask.track, ask.targets)
			// 预设可能有多行简介，固定底部操作并让正文单独滚动。
			ui.Scroll(c.Key("preview")).MaxHeight(max(86, height-270)).Children(func() {
				ui.Column(c).Gap(8).AlignItems(ui.Stretch).Children(func() {
					for _, id := range ask.targets {
						fields := posts[id]
						if strings.TrimSpace(fields.title) == "" {
							valid = false
						}
						ui.Column(c.Key(id)).Gap(5).Padding(12, 14).Radius(10).Background(p.sidebar).Children(func() {
							ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
								ui.Text(c, T(platformName(id))).FontSize(13).FontWeight(600)
								ui.Text(c, a.uploadAccountStatus(id, a.uploadAccount(id))).FontSize(11.5).TextColor(p.muted)
							})
							if strings.TrimSpace(fields.title) == "" {
								ui.Text(c, T("Set a title in Accounts & Upload")).FontSize(13).TextColor(p.accent)
							} else {
								ui.Text(c, fields.title).FontSize(14).FontWeight(600).LineHeight(1.4)
							}
							if fields.description != "" {
								ui.Text(c, fields.description).FontSize(12.5).TextColor(p.muted).LineHeight(1.45)
							}
							if len(fields.tags) > 0 {
								ui.Text(c, "#"+strings.Join(fields.tags, "  #")).FontSize(12).TextColor(p.muted)
							}
						})
					}
				})
			})
		}
		if ask.upload == nil {
			ui.Checkbox(c.Key("upload-ask-remember"), &ask.remember, T("Don't ask again")).FontSize(12.5)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if ui.Button(c.Key("upload-ask-cancel"), T("Cancel")).Clicked() {
				open = false
			}
			ui.Box(c).Grow(1)
			label := T("Publish publicly")
			if ask.upload == nil {
				label = T("Export and publish")
				if ui.Button(c.Key("export-only"), T("Export only")).Clicked() {
					ask.run(nil)
					open = false
				}
			}
			if pillButton(c.Key("upload-ask-go"), nil, label, p.accent, p.onAccent).Disabled(!valid).Clicked() && valid {
				if ask.remember {
					a.settings.UploadSkipPublicConfirm = true
					a.changed()
				}
				ask.run(ask.targets)
				open = false
			}
		})
	})
	if !open {
		a.uploadAsk = nil
	}
}
