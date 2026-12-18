package app

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mygo-music/internal/music"
	"mygo-music/internal/upload"
)

// 只存恢复任务卡所需的本地信息。恢复时重新预览当前预设，不保存网页内容或登录凭据。
type pendingUpload struct {
	Video    string                   `json:"video"`
	Size     int64                    `json:"size"`
	Modified int64                    `json:"modified"`
	Song     string                   `json:"song"`
	Artist   string                   `json:"artist,omitempty"`
	Results  map[string]*uploadResult `json:"results"`
}

func (a *app) saveUploads() bool {
	if a.uploadHistoryPath == "" {
		return true
	}
	pending := []pendingUpload{}
	for _, task := range a.backgroundTasks {
		u := task.upload
		if u == nil || u.work != nil || task.removed || len(u.results) == 0 || task.state == backgroundTaskSucceeded || task.state == backgroundTaskCanceled {
			continue
		}
		pending = append(pending, pendingUpload{Video: u.video, Size: u.size, Modified: u.modified,
			Song: u.track.Name, Artist: u.track.ArtistNames(), Results: u.results})
	}
	data, err := json.Marshal(pending)
	if err == nil {
		err = atomicWrite(a.uploadHistoryPath, data)
	}
	if err != nil {
		log.Printf("upload: saving pending uploads: %v", err)
		return false
	}
	return true
}

func (a *app) restoreUploads(path string) {
	a.uploadHistoryPath = path
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var pending []pendingUpload
	if err == nil {
		err = json.Unmarshal(data, &pending)
	}
	if err != nil {
		log.Printf("upload: restoring pending uploads: %v", err)
		return
	}
	// 恢复只创建任务卡，不启动浏览器。确认过的平台保持锁定，其他平台由用户决定是否补投。
	for _, record := range slices.Backward(pending) {
		if !filepath.IsAbs(record.Video) || !strings.EqualFold(filepath.Ext(record.Video), ".mp4") {
			continue
		}
		results := make(map[string]*uploadResult)
		incomplete := false
		for _, p := range uploadPlatforms {
			r := record.Results[p.id]
			if r == nil {
				continue
			}
			results[p.id] = r
			restoreUploadResult(r)
			if r.State != uploadConfirmed {
				incomplete = true
			}
		}
		if !incomplete {
			continue
		}
		tr := music.Track{Name: record.Song}
		if record.Artist != "" {
			tr.Artists = []music.Artist{{Name: record.Artist}}
		}
		task := a.newQuietBackgroundTask(tr.Name, T("Stage video"))
		u := a.attachVideoUpload(task, tr, record.Video, nil)
		u.results, u.size, u.modified = results, record.Size, record.Modified
		a.setUploadOutcome(u)
	}
}

// 作品与旧任务使用相同的恢复边界，提交后没有明确回执只能先核对。
func restoreUploadResult(r *uploadResult) {
	switch {
	case r.State == uploadConfirmed:
		return
	case r.State == uploadUncertain || r.Step == upload.Submitting || r.Step == upload.Verifying:
		r.State = uploadUncertain
	case r.State == uploadFailed && r.FormError != "":
		r.problem = r.FormError
	case r.State == uploadQueued || r.State == uploadActive || r.retryable():
		if problem := uploadProblemError(r.Problem); problem != nil {
			r.State, r.problem = uploadFailed, problem
			return
		}
		r.State, r.problem = uploadFailed, errUploadInterrupted
	default:
		r.State = uploadUncertain
	}
}

// 每次提交只依赖一份磁盘记录，删除任务卡不能解锁作品上的平台。
func (a *app) saveUploadState(u *videoUpload) bool {
	if u.work != nil {
		return a.saveVideoWorks()
	}
	return a.saveUploads()
}
