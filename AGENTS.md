# AGENTS.md

## Tests

Only write a test for behaviour that can actually break. If the code under test could change without the test noticing, or the test would fail on a harmless rewording, don't write it.

**Write tests for:**

- What input does: clicks, keys, drags, gestures and scrolling, and the state or effect they lead to (seeking when the progress bar is let go, Space after opening Now Playing, back and forward, flinging the cover, liking a song, leaving a station, switching source).
- Logic that doesn't need a view: parsing lyrics, formatting times and counts, the player's queue, seeking, fading and cache, decoding streams and images.
- A regression you just fixed. Say in the test's comment what went wrong.
- Frame budgets, in `perf_test.go`, so idle views don't start asking for frames they don't need.

**Don't write tests that:**

- Check that a list of labels shows on screen. That repeats the view code and breaks whenever the wording changes.
- Check default settings or the order of rows in a form.
- Test MyGo itself, for example that `AnimateTo` or a spring moves from 0 to 1.
- Depend on the wall clock. `ui.NewTester` starts its clock at the current time, so anything with a phase taken from the clock passes or fails depending on when the test runs. Also, `FramePending` ignores frames waiting on `After` or `Painter.After`.

**How:**

- Build views with `ui.NewTester` and set up the app with `newTestApp` (in `internal/app/helpers_test.go`). Find elements by their accessibility label, then `Click`, `RightClick`, `Press`/`Move`/`Release` or `Key`, and check the app's state afterwards.
- Swap out sources with `fakeSource` (in `internal/app/helpers_test.go`), setting the methods the test needs and deleting from `caps` what it should hide. Swap the clipboard and dialogs through package variables such as `copyText` and `pickFolders`, and restore the real one with `defer`.
- See what comes back from a source's goroutine with `posts` and `runPost`.
- Look at visuals instead of asserting on them. The `MM_FRAMES` tests save PNGs into that directory and skip when it isn't set. Check pixels only for coverage, such as whether a layer still covers the window.
- Start each test with a one-sentence comment saying the behaviour it checks, in the style of the code.
- Run `go test ./internal/...` before committing, and run a new UI test with `-count=5`. Fix or delete a flaky test; don't retry it.

## 分支规范

- **单主干开发**：`main` 是唯一长期分支，所有改动从最新 `origin/main` 切出短生命周期分支并通过 PR 合入，不在 `main` 上直接提交。`upstream/*`（`zxbdzh/oh-mygo-music`）仅作只读同步。
- **创建流程**：开工前确认工作区干净后执行 `git switch main && git pull --ff-only origin main && git switch -c <type>/<topic>`；若已在 `main` 上产生未提交改动，立即用 `git switch -c <type>/<topic>` 带到新分支。
- **命名格式**：统一使用 `<type>/<kebab-case-topic>`（全小写、连字符 `-` 分隔，避免 `task/4` 类无上下文编号）：
  - `feat/` 新功能、`fix/` 缺陷修复、`refactor/` 重构、`perf/` 性能、`ci/` 工作流与发版、`chore/` 维护配置、`docs/` 文档。
  - `sync/upstream-YYYY-MM-DD` 上游同步（大版本合入前可按需在旧 `main` 打本地 `anchor/YYYYMMDD-pre-<ver>`）。
  - `release/v<version>` 仅在发版变更需要单独 PR 审核时使用。
- **Worktree**：使用 `git worktree add` 临时对照或同步后，结束时用 `git worktree remove <path>` 移除，不要直接删目录导致 `prunable` 记录锁定分支。
- **发版与标签**：`.github/workflows/release.yml` 仅从 `refs/heads/main` 校验并监听 `internal/buildinfo/release.json` 与 `v*` 标签；普通特性分支不提前修改 `release.json` 版本号，也不在未合入提交上打 `v*` 标签。自有桌面版统一使用 `v<上游版本>-0.0.<N>`（避免与上游 `v0.0.x` 撞名），分享服务器镜像在合入 `main` 后打 `share-server-vX.Y.Z`。
- **合入与清理**：合入前运行 `go test ./internal/...`（涉及 `share-server/` 时补跑 `cd share-server && go test -count=1 ./...`）；PR 合入后及时清理本地分支并同步剪枝（`git branch -d <branch>`、`git fetch origin --prune`、`git worktree prune`）。
