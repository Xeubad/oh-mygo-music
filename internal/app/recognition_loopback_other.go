//go:build !windows

package app

// 系统声音回环只在 Windows 上有；别的平台让这一路明确不可用，而不是悄悄
// 退回环境声。
func newLoopbackCapture() (audioCapture, error) {
	return nil, errRecognitionSystem
}
