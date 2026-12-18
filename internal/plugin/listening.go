package plugin

import (
	"context"
	"errors"
	"time"

	"mygo-music/internal/i18n"
	"mygo-music/internal/listening"
)

// WebDAV 的地址、凭据和 HTTP 调用始终留在宿主，脚本只接触本机历史及定位信息。
func (p *Plugin) Listening(ctx context.Context, req listening.Request) listening.Result {
	var out listening.Result
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if p.manifest.ID != listening.Source || p.callContext(ctx, "listening", req, &out) != nil {
		out.Err = errors.New(i18n.T("Could not read the audiobook progress: check the Tomato plugin version and login"))
	}
	return out
}
