//go:build windows

package app

import (
	"os/exec"
	"syscall"
)

// createNoWindow 是 CREATE_NO_WINDOW：给控制台程序分配一个不可见的控制台。
const createNoWindow = 0x08000000

// hideConsole 让控制台程序不弹窗口。
//
// 宿主本身没有控制台；这时启动 ffmpeg 这类控制台程序，Windows 会为它新建
// 一个窗口（Win11 上通常是 Windows Terminal），每张 HEIC 封面就多一个。
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}
