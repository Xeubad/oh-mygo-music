# mygo screencast 补丁

律动视频导出需要 mygo 的 WebView 帧流，而 `v0.9.0` 只暴露了逐张 `CapturePage`
（1080p 约 20fps，达不到 30fps）。这里给 mygo 加一个 CDP `Page.startScreencast`
包装：`Window.StartScreencast` / `Window.StopScreencast`，Windows 实现，
其他平台编译时通过可选接口返回不支持。

## 使用

在构建、测试和 `go tool mygo` 之前运行：

```bash
bash tools/mygo-screencast/patch.sh
```

脚本会：

1. 按 `go.mod` 里的版本复制一份 mygo 模块到 `.cache/mygo-<version>`；
2. 应用 `screencast.patch`；
3. 生成 `go.work` 指向这份副本。

`go.work`、`go.work.sum` 和 `.cache/` 都是本机构建产物，不提交。
GitHub Actions 的 test/release 工作流已经在前一步调用同一个脚本。

## 升级 mygo 时

1. 更新 `go.mod` 的 mygo 版本；
2. 重新生成补丁：以新版本模块为 `a/`、应用改动后的模块为 `b/` 做 diff；
3. 重点复查四处：公共 `window.go`、`internal/windows/window.go` 的 screencast
   字段、`internal/windows/webview.go` 的实现、`webview_keys.go` 的事件 token；
4. 运行 `bash tools/mygo-screencast/patch.sh`，再跑
   `go test ./internal/stagevideo` 和 `go build .`。

上游如果合并了 screencast API，删除本目录、脚本调用和 `go.work`，直接使用
上游版本。
