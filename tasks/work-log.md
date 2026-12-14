# 工作日志

## 2026-12-10 — Release 补丁 CRLF 兼容
- **做了什么**：复现 `core.autocrlf=true` 转换补丁后 `git apply` 上下文匹配失败。通过 `.gitattributes` 固定补丁检出为 LF。`patch.sh` 通过标准输入向 `git apply` 传递 LF 补丁，检查公共和 Windows 实现的四个录屏方法后生成 `go.work`。
- **改动文件**：`.gitattributes`、`tools/mygo-screencast/patch.sh`、`tasks/work-log.md`。
- **验证**：隔离检出在 `core.autocrlf=true` 下仍使用 LF。强制转为 CRLF 后直接应用在四处失败，实际脚本对 LF 和 CRLF 均成功，运行前后 CRLF 补丁的原始字节哈希一致。移除一个预期方法的测试副本触发脚本报错，且未生成 `go.work`。`bash -n` 和 `go test ./internal/... -timeout 20m` 通过，共 19 个包、1639 个测试。通过 diff 核对 Release 的 Windows/macOS amd64/arm64 矩阵和更新文件逻辑，未运行远端 Release。
- **学到什么**：Git Windows 可能按 `core.autocrlf` 转换 `.patch` 文件；`git apply` 的 hunk 上下文按字节匹配，消费前统一 LF 可避免错配。
- **下次注意**：依赖 unified diff 文件的脚本需固定文件换行策略，并对预期应用结果做明确断言。

## 2026-12-14 — mygo 升级 v0.11.1 与 macOS 视图动画帧率修复
- **做了什么**：将 mygo 从 v0.9.0 升级到 v0.11.1（附带 oggvorbis v1.0.6）；适配 screencast 补丁在 v0.11.1 的 `internal/windows/window.go:1137` 关闭路径 hunk 上下文（`if w.closed` 后多了 destroying 两行）。在 mygo 补丁里新增 `ui.AnimationFrameRate`（`ui/runtime.go`：`next()` 的 `rt.animating` 分支用 `rt.pace(AnimationFrameRate)` 取代 `rt.pace(0)`），并在 `app.Run()` 设 `ui.AnimationFrameRate = 60`。原因：120Hz ProMotion 屏上视图动画按显示器刷新率每 8.3ms 重建整棵视图（一帧 20–40ms），限到 60 帧（16.7ms 预算）。
- **改动文件**：`go.mod`、`go.sum`、`tools/mygo-screencast/screencast.patch`、`internal/app/app.go`、`tasks/work-log.md`。
- **验证**：`go build ./...` 通过；`go test ./internal/... -count=1` 全通过（internal/app 145.7s）；0.9.1、0.9.2、0.10.0 patch/build 均通，0.11.1 改 hunk 后 patch/build 通过；0.11.1 `BenchmarkStageSwitch` 各风格 steadyP95 31–44ms、changeP95 40–46ms、lyricFrameP95 60–67ms。
- **学到什么**：mygo `Context.AnimationFrame` 走 `engine.pace(0)`=显示器刷新率（120Hz 即 8.3ms 一帧），而整棵 view 重建 20–40ms；`Painter.AnimationFrameRate(fps)` 只影响只重绘的 draw 路径，animating 分支无视 repaintRate。mygo 0.9.0 还有 paceRate 残留 bug，0.9.1 已修。
- **下次注意**：升级 mygo 后先跑 `bash tools/mygo-screencast/patch.sh` 看 hunk 上下文是否还对；对 `ui` 包加的本地 API 一并放在 screencast.patch 里。
