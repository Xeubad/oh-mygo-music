# 第三方声明

本项目以 **AGPL-3.0** 分发，见 [LICENSE](LICENSE)。下列组件随发行包一同构建或以源码方式获取；本文件记录来源与许可，不改变项目自身的许可。

## NeteaseCloudMusic-Audio-Recognize-Reverse

- 来源：https://github.com/XiaoMengXinX/NeteaseCloudMusic-Audio-Recognize-Reverse
- 固定版本：`v0.0.0-20261102202333-5d7f00f8e902`（commit `5d7f00f8e902`），`go.mod`/`go.sum` 固定
- 许可证：GNU General Public License v3.0（GPL-3.0），见该仓库 `LICENSE`
- 用途：听歌识曲时在本机计算网易云音频指纹；仓库不包含、本项目也不使用网易浏览器扩展的 `afp.js` / `afp.wasm.js`
- 未修改该组件源码

该组件在构建时用到的传递依赖：

| 模块 | 许可证 |
|---|---|
| `github.com/go-audio/audio`、`riff`、`wav` | Apache-2.0 |
| `github.com/kazzmir/opus-go` | BSD-3-Clause |
| `github.com/pion/opus` | MIT |

## go-wca

- 来源：https://github.com/moutend/go-wca
- 固定版本：`v0.3.0`，`go.mod`/`go.sum` 固定
- 许可证：MIT
- 用途：Windows 听歌识曲的「系统声音」来源，用 WASAPI 共享模式回环读取默认播放端点的输出混音
- 未修改该组件源码

## go-ole

- 来源：https://github.com/go-ole/go-ole
- 固定版本：`v1.3.0`，`go.mod`/`go.sum` 固定
- 许可证：MIT
- 用途：`go-wca` 调用 Windows COM 接口的依赖；仅在 Windows 构建时参与
- 未修改该组件源码

## myMusic

- 来源：https://github.com/mytv-android/myMusic
- 许可证：GNU Affero General Public License v3.0（AGPL-3.0），见该仓库 `LICENSE`
- 用途：封面墙与部分交互的参考来源
- 直接移植的源码：`internal/app/wall_reflow.go` 中 192 种放大重排表原样照抄自 myMusic 的对应实现
- 参考并对齐的部分：封面墙的模板版式、镜头与卡片弹簧参数、大卡布局与按钮反馈、四档封面染色、关灯、换歌配色过渡、背景光晕、信息胶囊、底部设置抽屉、回到正在播放、Ctrl+滚轮缩放，以及聚合漫游的权重文案和错误格式、多源更新镜像
- 本项目与 myMusic 同为 AGPL-3.0，移植与参考部分按同一许可证使用；如需核对，请以上游仓库当前源码为准

## Folia 歌词舞台

Oh MyGo Music 的流光、云阶与倾诉参考了 Folia 的 `classic`、`partita`、`tilt`。2026 年 12 月 7 日参照 chthollyphile 与 Folia 贡献者发布的 v0.8.2（`2ac1f6262d2f9f342217ea7a0b3df5bf63c9f72b`）改进流光、云阶，并以 MyGo 原生文字与绘图实现心象、浮名和手动单曲配色。Folia 源码按 GNU Affero General Public License v3.0 发布。[标签源码与许可](https://github.com/chthollyphile/folia-major/blob/v0.8.2/LICENSE)

| Folia 参考文件 | 本项目实现 |
|---|---|
| [`classic`、`partita`、`tilt`](https://github.com/chthollyphile/folia-major/tree/v0.8.2/src/components/visualizer) | `internal/app/ui_stage.go`、`ui_stage_styles.go`、`stage_layout.go` |
| [`cadenza`](https://github.com/chthollyphile/folia-major/tree/v0.8.2/src/components/visualizer/cadenza) | `internal/app/ui_stage_cadenza.go` |
| [`fume`](https://github.com/chthollyphile/folia-major/tree/v0.8.2/src/components/visualizer/fume) | `internal/app/ui_stage_fume.go` |
| [`useThemeController.ts`](https://github.com/chthollyphile/folia-major/blob/v0.8.2/src/hooks/useThemeController.ts) | `internal/app/stage_palette.go`、`internal/ai/palette.go` |

这些实现使用 MyGo 的系统字体和本项目的图标；验收样例 `stagePreviewSong` 使用自写文本。

舞台沿用 MyGo 已依赖的 go-text/typesetting v0.3.5 识别 Unicode 字素边界，Copyright 2021 The go-text authors，许可为 `Unlicense OR BSD-3-Clause`。[go-text/typesetting 许可](https://github.com/go-text/typesetting/blob/v0.3.5/LICENSE)

## 与 AGPL-3.0 的组合

本项目是 AGPL-3.0。GPL-3.0 第 13 节允许把 GPL-3.0 作品与 AGPL-3.0 作品链接或组合为一件作品并分发；组合作品整体按 AGPL-3.0 分发，AGPL-3.0 第 13 节的网络条款适用于整个组合。上述宽松许可依赖与 AGPL-3.0 兼容。

**分发义务（待发版检查）**：发布安装包时需随附本声明与 GPL-3.0 全文或其链接，并向接收者提供对应源码的获取方式——本项目源码，以及 `NeteaseCloudMusic-Audio-Recognize-Reverse` 上述固定版本的源码。具体发行 bundled 内容与源码提供方式在发版检查时核对；本次任务不构建、不发布安装包。
