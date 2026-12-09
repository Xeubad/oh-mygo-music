# 工作日志

## 2026-12-10 — Release 补丁 CRLF 兼容
- **做了什么**：复现 `core.autocrlf=true` 转换补丁后 `git apply` 上下文匹配失败。通过 `.gitattributes` 固定补丁检出为 LF。`patch.sh` 通过标准输入向 `git apply` 传递 LF 补丁，检查公共和 Windows 实现的四个录屏方法后生成 `go.work`。
- **改动文件**：`.gitattributes`、`tools/mygo-screencast/patch.sh`、`tasks/work-log.md`。
- **验证**：隔离检出在 `core.autocrlf=true` 下仍使用 LF。强制转为 CRLF 后直接应用在四处失败，实际脚本对 LF 和 CRLF 均成功，运行前后 CRLF 补丁的原始字节哈希一致。移除一个预期方法的测试副本触发脚本报错，且未生成 `go.work`。`bash -n` 和 `go test ./internal/... -timeout 20m` 通过，共 19 个包、1639 个测试。通过 diff 核对 Release 的 Windows/macOS amd64/arm64 矩阵和更新文件逻辑，未运行远端 Release。
- **学到什么**：Git Windows 可能按 `core.autocrlf` 转换 `.patch` 文件；`git apply` 的 hunk 上下文按字节匹配，消费前统一 LF 可避免错配。
- **下次注意**：依赖 unified diff 文件的脚本需固定文件换行策略，并对预期应用结果做明确断言。
