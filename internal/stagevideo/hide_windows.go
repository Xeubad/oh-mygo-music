//go:build windows

package stagevideo

import (
	"os/exec"
	"syscall"
)

// hideWindow 让 ffmpeg 不在用户桌面闪出控制台窗口。
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
