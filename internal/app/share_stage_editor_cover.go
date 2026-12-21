package app

import (
	"bytes"
	"errors"
	"image"
	"io"
	"os"

	"github.com/egoist/mygo"
)

var pickShareCover = mygo.Dialog.Open
var errShareCoverSize = errors.New("cover exceeds size limit")

func (a *app) changeShareCover(d *shareDraft) {
	options := mygo.OpenDialogOptions{Parent: a.win, Title: T("Change Cover…"), Filters: []mygo.FileFilter{{Name: T("Cover"), Extensions: []string{"jpg", "jpeg", "png", "webp"}}}}
	d.coverLoading = true
	a.shareChanged(d)
	go func() {
		paths, err := pickShareCover(options)
		var img image.Image
		if err == nil && len(paths) > 0 {
			img, err = readShareCover(paths[0])
		}
		a.post(func() {
			d.coverLoading = false
			if a.sharing != d || !ensureSignal(&d.open).Peek() || d.onlinePublishing || d.exporting {
				a.shareChanged(d)
				return
			}
			switch {
			case errors.Is(err, errShareCoverSize):
				d.status = T("Choose an image up to 10 MB and 24 megapixels")
			case err != nil:
				d.status = T("Could not open the cover image")
			case img != nil:
				d.cover, d.coverError, d.coverChanged = img, nil, true
				d.status = ""
				d.onlineRevision++
			}
			// 选图时其他编辑可能在等待封面，取消或解码失败也要恢复预览。
			if img != nil || d.preview == nil {
				a.requestShareRender()
			} else {
				a.shareChanged(d)
			}
		})
	}()
}

func readShareCover(path string) (image.Image, error) {
	const maxBytes = 10 << 20
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errShareCoverSize
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > 24_000_000/cfg.Height {
		return nil, errShareCoverSize
	}
	img, err := decodeImage(data)
	if err != nil {
		return nil, err
	}
	if max(cfg.Width, cfg.Height) > 1200 {
		img, _, err = shrinkArt(img, 1200)
	}
	return img, err
}
