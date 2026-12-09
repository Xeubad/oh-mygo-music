//go:build !windows

package stagevideo

import "os/exec"

func hideWindow(*exec.Cmd) {}
