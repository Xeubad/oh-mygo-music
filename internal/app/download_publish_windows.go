package app

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// 新歌词验证完成前不允许播放器读取或锁住，删除共享允许失败时撤销本次链接。
func guardDownloadLyrics(path string) (func(), error) {
	name, err := downloadLyricsWindowsPath(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "guard lyrics", Path: path, Err: err}
	}
	return func() { _ = windows.CloseHandle(handle) }, nil
}

func downloadLyricsWindowsPath(path string) (*uint16, error) {
	// 与 os.Link 一样支持长路径，包括深层下载目录和网络共享。
	full, err := windows.FullPath(path)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(full, `\\?\`) && !strings.HasPrefix(full, `\\.\`) {
		if strings.HasPrefix(full, `\\`) {
			full = `\\?\UNC\` + full[2:]
		} else {
			full = `\\?\` + full
		}
	}
	return windows.UTF16PtrFromString(full)
}
