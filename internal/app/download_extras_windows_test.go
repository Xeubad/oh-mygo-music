package app

import (
	"syscall"
	"testing"
)

// Windows 锁住旧 LRC 时，有无新歌词都选新名称，旧歌词始终可读且内容不变。
func TestDownloadKeepsWindowsLockedLyrics(t *testing.T) {
	testFixedDownloadKeepsLyrics(t, func(t *testing.T, path string) {
		name, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			t.Fatal(err)
		}
		// 允许其他进程读取歌词，但不允许写入、删除或改名。
		handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := syscall.CloseHandle(handle); err != nil {
				t.Error(err)
			}
		})
	})
}
