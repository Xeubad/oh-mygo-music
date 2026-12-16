package plugin

import (
	"context"
	"errors"
	"time"

	"mygo-music/internal/listening"
)

// WebDAV 的地址、凭据和 HTTP 调用始终留在宿主，脚本只接触本机历史及定位信息。
func (p *Plugin) Listening(ctx context.Context, req listening.Request) listening.Result {
	var out listening.Result
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if p.manifest.ID != listening.Source || p.callContext(ctx, "listening", req, &out) != nil {
		out.Err = errors.New("未能读取听书进度，请确认番茄插件版本和登录身份")
	}
	return out
}
