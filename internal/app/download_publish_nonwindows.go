//go:build !windows

package app

// Unix 允许撤销仍被其他进程打开的硬链接。
func guardDownloadLyrics(string) (func(), error) {
	return func() {}, nil
}
