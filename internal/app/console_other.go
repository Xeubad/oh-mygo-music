//go:build !windows

package app

import "os/exec"

// hideConsole 在其他平台无事可做：这些平台的子进程本来就不开新窗口。
func hideConsole(cmd *exec.Cmd) {}
