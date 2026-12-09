# 工作日志

## 2026-12-10 — Release 补丁 CRLF 兼容
- **做了什么**：复现 Windows CRLF checkout 下 `git apply` hunk miss；临时归一化补丁后应用成功，并在 `patch.sh` 中加入落地后符号检查；通过 `.gitattributes` 固定补丁文件为 LF。
- **改动文件**：`.gitattributes`、`tools/mygo-screencast/patch.sh`。
- **验证**：原样 CRLF 补丁失败而 LF 归一化副本成功；实际 `bash tools/mygo-screencast/patch.sh` 成功；`go test ./internal/... -timeout 20m` 通过（19 packages、1639 tests）；确认 Release workflow 的 Windows/macOS amd64/arm64 矩阵及更新文件逻辑无改动。
- **学到什么**：Git Windows 可能按 `core.autocrlf` 转换 `.patch` 文件；`git apply` 的 hunk 上下文按字节匹配，消费前统一 LF 可避免错配。
- **下次注意**：依赖 unified diff 文件的脚本需固定文件换行策略，并对预期应用结果做明确断言。
