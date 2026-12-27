package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// 已发布的二维码标识音频；仅改变展示内容时不更换地址。
func (d *shareDraft) usesPublishedAudio() bool {
	if d.onlineURL == "" {
		return false
	}
	m := d.metadata
	if m == nil {
		return d.onlineRevision == d.onlinePublishedRevision
	}
	if d.onlineMode != m.Mode || d.onlineQuality != m.Quality {
		return false
	}
	if d.onlineMode != "clip" {
		return true
	}
	start, end, ok := d.clipRange()
	return ok && start.Milliseconds() == m.ClipStartMs && end.Milliseconds() == m.ClipEndMs
}

type shareEdition struct {
	ID       string        `json:"id"`
	URL      string        `json:"url"`
	Revision string        `json:"revision"`
	Metadata shareMetadata `json:"metadata"`
	HasCover bool          `json:"hasCover"`
}

type shareChange struct {
	Revision string        `json:"revision"`
	Metadata shareMetadata `json:"metadata"`
	Cover    []byte        `json:"cover,omitempty"`
}

var errShareEditUnsupported = errors.New("share editing is not supported")

func (c *shareClient) edition(ctx context.Context, id string, change *shareChange) (shareEdition, error) {
	var result shareEdition
	if id == "" || url.PathEscape(id) != id || id == "." || id == ".." {
		return result, errShareUnavailable
	}
	method := http.MethodGet
	var body io.Reader
	var size int64
	if change != nil {
		data, err := json.Marshal(change)
		if err != nil {
			return result, err
		}
		method, body, size = http.MethodPut, bytes.NewReader(data), int64(len(data))
	}
	resp, err := c.request(ctx, method, "/api/shares/"+id+"/edit", body, size, "application/json", nil)
	if err != nil {
		return result, err
	}
	if resp.StatusCode == http.StatusMethodNotAllowed || resp.StatusCode == http.StatusNotFound && !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		resp.Body.Close()
		return result, errShareEditUnsupported
	}
	if err := decodeShareResponse(resp, &result); err != nil {
		return result, err
	}
	if result.ID != id || result.Revision == "" || result.URL == "" || result.Metadata.Title == "" {
		return result, errShareUnavailable
	}
	return result, nil
}

func shareEditError(err error) string {
	var credential shareCredentialError
	if errors.As(err, &credential) {
		return credential.Error()
	}
	if errors.Is(err, errShareUnavailable) {
		return T("This share is no longer available.")
	}
	var failure *shareServiceError
	if errors.Is(err, errShareEditUnsupported) {
		return T("Upgrade the share server to edit this link, or create a new link.")
	}
	if errors.As(err, &failure) {
		switch failure.Status {
		case 409:
			return T("This share changed. Reopen it from My Shares before editing.")
		case 404, 410:
			return T("This share is no longer available.")
		case 401, 403:
			return T("Share service denied access")
		}
	}
	return T("Could not edit this share. Check the connection and try again.")
}

// 仅向配置的服务取图，不把管理凭据发送到公开链接或其重定向地址。
func (c *shareClient) editionCover(ctx context.Context, id string) (image.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/s/"+url.PathEscape(id)+"/cover", nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errShareUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (20<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 20<<20 {
		return nil, errShareCoverSize
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > 36_000_000/cfg.Height {
		return nil, errShareCoverSize
	}
	return png.Decode(bytes.NewReader(data))
}

func (a *app) editListedShare(item shareListItem) {
	if a.shareListLoading || item.Status != "ready" {
		return
	}
	serverURL := a.settings.ShareServerURL
	a.shareListLoading, a.shareListError = true, ""
	bump(a.settingsRev)
	previous, epoch := a.sharing, a.shareTokenEpoch
	go func() {
		client, err := a.shareClientFor(serverURL)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var edition shareEdition
		var cover image.Image
		if err == nil {
			edition, err = client.edition(ctx, item.ID, nil)
			if err == nil && edition.HasCover {
				cover, err = client.editionCover(ctx, item.ID)
			}
		}
		a.post(func() {
			a.shareListLoading = false
			defer bump(a.settingsRev)
			if a.quitting || a.sharing != previous || a.shareTokenEpoch != epoch || a.settings.ShareServerURL != serverURL {
				return
			}
			if err != nil {
				a.shareListError = shareEditError(err)
				return
			}
			if previous != nil {
				a.stopSharePreview(previous)
				ensureSignal(&previous.open).Set(false)
			}
			d := edition.draft(client.baseURL)
			d.activeOrigin = client.baseURL
			d.cover = cover
			a.sharing = d
			a.requestShareRender()
		})
	}()
}

func (e shareEdition) draft(origin string) *shareDraft {
	m := e.Metadata
	tr := music.Track{ID: m.TrackID, Name: m.Title, Source: m.SourceID, PlaybackID: m.PlaybackID, Duration: m.DurationMs, URL: m.SourceURL}
	if m.Artists != "" {
		tr.Artists = []music.Artist{{Name: m.Artists}}
	}
	stage := shareStageLook{Style: m.StageStyle, Appearance: m.StageAppearance, Bg: m.StageBg, Theme: m.StageTheme, Tuning: m.StageTuning, BgTuning: m.StageBgTuning, WaveStyle: m.StageWaveStyle, DisableNoLyricsWave: m.StageDisableNoLyricsWave, FontScale: float32(m.StageFontScale), Language: m.StageLanguage, Intensity: m.StageIntensity, BeatMode: m.StageBeatMode}
	if stage.Bg == "url" || stage.Bg == "" {
		stage.Bg, stage.BgTuning = "latent", nil
	}
	if stage.FontScale <= 0 {
		stage.FontScale = 1
	}
	if stage.Intensity == "" {
		stage.Intensity = "standard"
	}
	if stage.WaveStyle == "" {
		stage.WaveStyle = "aurora"
	}
	template := m.Template
	if template == "minimal" {
		template = ""
	}
	d := &shareDraft{track: tr, open: ui.NewSignal(true), onlineID: e.ID, onlineURL: e.URL, editRevision: e.Revision, publishedOrigin: origin, metadata: &m, onlineMode: m.Mode, onlineQuality: m.Quality, cardOnline: true, selected: map[int]bool{}, stage: &stage, presentation: &sharePresentation{template: template, square: m.CardSquare}, clipStart: time.Duration(m.ClipStartMs) * time.Millisecond, clipEnd: time.Duration(m.ClipEndMs) * time.Millisecond}
	for _, line := range m.Lyrics {
		l := lyrics.Line{Text: line.Text, Translation: line.Translation, At: time.Duration(line.AtMs) * time.Millisecond, End: time.Duration(line.EndMs) * time.Millisecond, AtSource: line.EndMs > line.AtMs, EndSource: line.EndMs > line.AtMs, WordsSource: len(line.Words) > 0}
		for _, word := range line.Words {
			l.Words = append(l.Words, lyrics.Word{Text: word.Text, Start: time.Duration(word.StartMs) * time.Millisecond, End: time.Duration(word.EndMs) * time.Millisecond})
		}
		d.lines = append(d.lines, l)
		d.timingReliable = d.timingReliable || l.AtSource
	}
	for _, idx := range m.SelectedLineIndexes {
		if idx >= 0 && idx < len(d.lines) {
			d.selected[idx] = true
		}
	}
	return d
}

func (a *app) updateShareLink(d *shareDraft) {
	if d.onlinePublishing || d.exporting || !d.usesPublishedAudio() || d.metadata == nil {
		return
	}
	defer a.shareChanged(d)
	if d.editRevision == "" {
		d.editUnsupported = true
		d.status = shareEditError(errShareEditUnsupported)
		return
	}
	serverURL := a.settings.ShareServerURL
	if origin, err := normalizeShareServerURL(serverURL); err != nil || origin != d.publishedOrigin {
		d.status = T("Open this link from its original share server.")
		return
	}
	// 从原记录出发，只覆盖展示字段；不按此刻播放器的曲目或评论重建分享。
	metadata := *d.metadata
	p := a.sharePresentation(d)
	metadata.Template = p.template
	if metadata.Template == "" {
		metadata.Template = "minimal"
	}
	metadata.CardSquare = p.square
	metadata.SelectedLineIndexes = selectedIndexes(d.selected)
	if d.stage != nil {
		metadata.setStage(*d.stage)
	} else {
		metadata.setStage(a.shareStageFor(&d.track))
	}
	if d.lyricsChanged {
		fresh := *d
		fresh.metadata = nil
		next, err := a.onlineShareMetadata(&fresh)
		if err != nil {
			d.status = err.Error()
			return
		}
		metadata.Lyrics = next.Lyrics
		for i := range metadata.Lyrics {
			if i < len(d.metadata.Lyrics) {
				metadata.Lyrics[i].StageEndMs = d.metadata.Lyrics[i].StageEndMs
			}
		}

	}
	d.onlinePublishing, d.onlineError, d.status = true, nil, T("Updating original link…")
	id, revision, cover, changed := d.onlineID, d.editRevision, d.cover, d.coverChanged
	go func() {
		change := shareChange{Revision: revision, Metadata: metadata}
		var result shareEdition
		var err error
		if changed {
			change.Cover, err = encodeShareCover(cover)
		}
		var client *shareClient
		if err == nil {
			client, err = a.shareClientFor(serverURL)
		}
		if err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
			defer cancel()
			result, err = client.edition(ctx, id, &change)
		}
		a.post(func() {
			d.onlinePublishing = false
			defer a.shareChanged(d)
			if a.quitting || id != d.onlineID || revision != d.editRevision {
				return
			}
			if err != nil {
				d.onlineError, d.status = err, shareEditError(err)
				d.editUnsupported = errors.Is(err, errShareEditUnsupported)
				return
			}
			d.metadata, d.editRevision = &result.Metadata, result.Revision
			d.coverChanged, d.lyricsChanged = false, false
			d.onlinePublishedRevision = d.onlineRevision
			d.onlinePublishedSnapshot = result.Revision
			d.shareCover = nil
			d.status = T("Original link updated")
			for i := range a.shareList {
				if a.shareList[i].ID == id && a.settings.ShareServerURL == client.baseURL {
					a.shareList[i].Template = metadata.Template
					bump(a.settingsRev)
					break
				}
			}
		})
	}()
}

// 播放器按音频身份分流：复制、显示或修复已发布链接永远不隐式创建。
func (a *app) deliverExistingLink(d *shareDraft, output shareOutput) {
	if d.onlinePublishing || d.exporting || !d.usesPublishedAudio() || a.quitting {
		return
	}
	if output != shareOutputCopyLink && (len(d.png) == 0 || d.pngURL != d.onlineURL) {
		return
	}
	defer a.shareChanged(d)
	serverURL := a.settings.ShareServerURL
	if origin, err := normalizeShareServerURL(serverURL); err != nil || origin != d.publishedOrigin {
		d.status = T("Open this link from its original share server.")
		return
	}
	id, link, task := d.onlineID, d.onlineURL, d.backgroundTask
	d.exporting = true
	go func() {
		client, err := a.shareClientFor(serverURL)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var result *shareResult
		if err == nil {
			result, err = client.get(ctx, id)
		}
		a.post(func() {
			d.exporting = false
			defer a.shareChanged(d)
			if a.quitting || d.onlineID != id || d.onlineURL != link || task != nil && task.removed {
				return
			}
			if err == nil && (result.Status != "ready" || result.ID != id || result.URL != link) {
				err = errShareUnavailable
			}
			if err != nil {
				d.onlineError, d.status = err, shareEditError(err)
				if task != nil {
					task.status = d.status
				}
				return
			}
			switch output {
			case shareOutputCopyLink:
				a.copyPublishedShareLink(d)
			case shareOutputCopyImage:
				a.copyPreparedShareImage(d)
			case shareOutputSaveImage:
				a.savePreparedShareImage(d)
			}
		})
	}()
}
