package app

import (
	"os"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// uploadAsk 是一次等用户确认公开投稿的上传；确认后才真正开始。
type uploadAsk struct {
	track    music.Track
	targets  []string
	remember bool
	upload   *videoUpload
	run      func(targets []string)
}

// uploadPreset 是一个平台写死在设置里的投稿预设：标题模板、简介、标签。
// 标题和简介里的 {song} 与 {artist} 在投稿时换成这首歌的实际值。
type uploadPreset struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Tags        string `json:"tags,omitempty"`
}

// stageVideoUploadTitle 是两个平台共用的稿件标题：歌手 - 歌名。
func stageVideoUploadTitle(tr music.Track) string {
	if artists := tr.ArtistNames(); artists != "" {
		return artists + " - " + tr.Name
	}
	return tr.Name
}

// uploadPresetText 把 {song} 与 {artist} 换成这首歌的值；留空时用默认值。
func uploadPresetText(template, fallback string, tr music.Track) string {
	text := strings.TrimSpace(template)
	if text == "" {
		return fallback
	}
	return strings.NewReplacer(
		"{song}", tr.Name,
		"{artist}", tr.ArtistNames(),
	).Replace(text)
}

// uploadPresetTags 把预设里按逗号、顿号或换行分开的标签拆开，去掉空项和重复。
func uploadPresetTags(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == '\n' || r == ' ' || r == '#'
	})
	tags := make([]string, 0, len(fields))
	for _, tag := range fields {
		tag = strings.TrimSpace(tag)
		if tag == "" || slices.Contains(tags, tag) {
			continue
		}
		tags = append(tags, tag)
	}
	return tags
}

// uploadPostsFor 给出这次要投的每个平台各自的字段；没勾的平台不在里面。
func (a *app) uploadPostsFor(tr music.Track, targets []string) map[string]uploadPostFields {
	posts := make(map[string]uploadPostFields, len(targets))
	for _, target := range targets {
		posts[target] = a.uploadFieldsFor(target, tr)
	}
	return posts
}

// uploadFieldsFor 把设置里的预设套到这首歌上，得到这个平台要填的字段。
func (a *app) uploadFieldsFor(platform string, tr music.Track) uploadPostFields {
	preset := a.settings.UploadPresets[platform]
	if preset == nil {
		preset = &uploadPreset{}
	}
	return uploadPostFields{
		title:       uploadPresetText(preset.Title, stageVideoUploadTitle(tr), tr),
		description: uploadPresetText(preset.Description, "", tr),
		tags:        uploadPresetTags(uploadPresetText(preset.Tags, "", tr)),
	}
}

// uploadPostFields 是一个平台这次要填的标题、简介和标签，模板已经展开。
type uploadPostFields struct {
	title       string
	description string
	tags        []string
}

// uploadTargets 读出上次勾选的平台；没记录时退回已登录的平台。
func (a *app) uploadTargets() []string {
	stored := strings.TrimSpace(a.settings.UploadTargets)
	// 「none」表示用户明确选了不投稿，和从未选过区分开。
	if stored == "none" {
		return nil
	}
	selected := strings.Split(stored, ",")
	var ids []string
	for _, platform := range uploadPlatforms {
		if stored != "" && slices.Contains(selected, platform.id) || stored == "" && a.settings.UploadSignedIn[platform.id] {
			ids = append(ids, platform.id)
		}
	}
	return ids
}

// uploadTargetChosen 报告某个平台在这轮导出里是否被勾选。
func uploadTargetChosen(ids []string, id string) bool {
	for _, have := range ids {
		if have == id {
			return true
		}
	}
	return false
}

// toggleUploadTarget 勾上或取消一个平台，顺序沿用 uploadPlatforms。
func toggleUploadTarget(ids []string, id string) []string {
	var out []string
	for _, platform := range uploadPlatforms {
		chosen := uploadTargetChosen(ids, platform.id)
		if platform.id == id {
			chosen = !chosen
		}
		if chosen {
			out = append(out, platform.id)
		}
	}
	return out
}

func (a *app) setUploadTargets(ids []string) {
	value := strings.Join(ids, ",")
	if value == "" {
		value = "none"
	}
	if a.settings.UploadTargets == value {
		return
	}
	a.settings.UploadTargets = value
	a.changed()
}

// uploadHeadful 报告是否显示投稿窗口。调试自动化时设 MYGO_UPLOAD_HEADFUL=1，
// 正常播放时窗口保持隐藏，不打断听歌。
func uploadHeadful() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("MYGO_UPLOAD_HEADFUL"))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func platformName(id string) string {
	for _, platform := range uploadPlatforms {
		if platform.id == id {
			return platform.name
		}
	}
	return id
}

// platformNames 把平台 id 变成界面上的名字，用逗号连起来。
func platformNames(ids []string) string {
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, T(platformName(id)))
	}
	return strings.Join(names, ", ")
}

// 补投和失败重试都明确选择平台。已提交或待核对的目标不能再次提交。
func (a *app) requestStageVideoUpload(u *videoUpload) {
	if u.task.removed || u.task.state == backgroundTaskRunning || a.uploadAsk != nil {
		return
	}
	var targets []string
	for _, p := range uploadPlatforms {
		if r := u.results[p.id]; r != nil && r.retryable() {
			targets = append(targets, p.id)
		}
	}
	a.uploadAsk = &uploadAsk{track: u.track, upload: u, targets: targets, run: func(chosen []string) {
		if !u.task.removed && u.task.state != backgroundTaskRunning {
			a.queueUpload(u, chosen, a.uploadPostsFor(u.track, chosen))
		}
	}}
}

// uploadAskDialog 在公开投稿前问一次，用户可以顺手关掉以后的询问。
func (a *app) uploadAskDialog(c *ui.Context) {
	ask := a.uploadAsk
	if ask == nil {
		return
	}
	p := a.pal
	open := true
	ui.DialogBase(c.Key("upload-ask"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(420).Padding(18, 20).Gap(12).Radius(16).
			Background(p.bg).Border(1, p.hairline).TextColor(p.text)
		ui.Text(c, T("Publish this video?")).FontSize(17).FontWeight(700)
		if ask.upload == nil {
			ui.Text(c, Tf("The video will be public on %s straight away.", platformNames(ask.targets))).FontSize(12.5).TextColor(p.muted).LineHeight(1.5)
			ui.Checkbox(c.Key("upload-ask-remember"), &ask.remember, T("Don't ask again")).FontSize(12.5)
		} else {
			ui.Text(c, T("Choose where to publish")).FontSize(12.5).TextColor(p.muted)
			for _, p := range uploadPlatforms {
				r := ask.upload.results[p.id]
				if r != nil && !r.retryable() {
					continue
				}
				checked := uploadTargetChosen(ask.targets, p.id)
				if ui.Checkbox(c.Key("ask-"+p.id), &checked, T(p.name)).Clicked() {
					ask.targets = toggleUploadTarget(ask.targets, p.id)
				}
			}
		}
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c.Key("upload-ask-cancel"), T("Cancel")).Clicked() {
				open = false
			}
			if ui.Button(c.Key("upload-ask-go"), T("Publish")).Disabled(len(ask.targets) == 0).Clicked() {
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
