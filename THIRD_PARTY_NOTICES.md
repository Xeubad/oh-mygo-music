# 第三方声明

本项目以 **AGPL-3.0** 分发，见 [LICENSE](LICENSE)。下列组件随发行包一同构建或以源码方式获取；本文件记录来源与许可，不改变项目自身的许可。

## 思源宋体 CN SemiBold 2.003

- [Adobe Source Han Serif](https://github.com/adobe-fonts/source-han-serif) 的简体中文半粗体用于桌面首页、歌手与专辑标题，字体文件保持原样。
- Copyright 2017-2024 Adobe. Reserved Font Name 'Source'. [SIL Open Font License 1.1](resources/SourceHanSerif-LICENSE.txt)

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

Oh MyGo Music 的流光与云阶参考了 Folia 的 `classic` 与 `partita`。2026 年 12 月 7 日参照 chthollyphile 与 Folia 贡献者发布的 v0.8.2（`2ac1f6262d2f9f342217ea7a0b3df5bf63c9f72b`）改进流光、云阶，并以 MyGo 原生文字与绘图实现心象、浮名和手动单曲配色。Folia 源码按 GNU Affero General Public License v3.0 发布。[标签源码与许可](https://github.com/chthollyphile/folia-major/blob/v0.8.2/LICENSE)

| Folia 参考文件 | 本项目实现 |
|---|---|
| [`classic`、`partita`](https://github.com/chthollyphile/folia-major/tree/v0.8.2/src/components/visualizer) | `internal/app/ui_stage.go`、`ui_stage_styles.go`、`stage_layout.go` |
| [`cadenza`](https://github.com/chthollyphile/folia-major/tree/v0.8.2/src/components/visualizer/cadenza) | `internal/app/ui_stage_cadenza.go` |
| [`fume`](https://github.com/chthollyphile/folia-major/tree/v0.8.2/src/components/visualizer/fume) | `internal/app/ui_stage_fume.go` |
| [`useThemeController.ts`](https://github.com/chthollyphile/folia-major/blob/v0.8.2/src/hooks/useThemeController.ts) | `internal/app/stage_palette.go`、`internal/ai/palette.go` |

上述 Go 绘制路径用于兼容回退。完整舞台由本地 WebView 加载 `internal/stageweb/stage.zip`，主播放界面、快捷键和音频仍由 MyGo 负责。2026 年 12 月 7 日的适配保留上游 18 个渲染器和 6 个背景，替换播放器外壳，接入本地时钟、封面、暂停帧控制和可选节拍分析，并修订浮名在暂停定位时的相机落点。验收歌曲 `stagePreviewSong` 使用本项目原创歌词。

`internal/app/stagepreviews/` 的样式缩略图及悬停预览帧来自 `TestFoliaEmbeddedFrames` 对上述嵌入渲染器和原创验收歌词的取帧。

| 随包组件或数据 | 来源和许可 |
|---|---|
| 视觉样式、背景、镜头、分词与节拍运行时 | chthollyphile 与 Folia 贡献者。源目录 `src/components/visualizer`、`src/utils/lyrics`、`src/services/analysis`、`src/services/beatFx`，AGPL-3.0。固定上游版本、构建脚本、变更和宿主入口见 `internal/stageweb/build.py`、`internal/stageweb/frontend`。[固定源码](https://github.com/chthollyphile/folia-major/tree/2ac1f6262d2f9f342217ea7a0b3df5bf63c9f72b) |
| JavaScript 依赖与图标 | 包内 `licenses/` 按依赖保存名称、版本、来源及许可。React、Motion、PixiJS、Three.js、Pretext 等使用 MIT，`postprocessing` 使用 Zlib，Paper Shaders 及 BudouX 使用 Apache-2.0，OpenCC JS 使用 MIT AND Apache-2.0，Lucide 含 ISC 与 Feather 衍生图标的 MIT 署名。[锁文件](https://github.com/chthollyphile/folia-major/blob/v0.8.2/package-lock.json) |
| 中文字体及词典 | Noto Serif SC 经 Fontsource 5.2.9 分发，OFL-1.1 全文随字体保存在 `fonts/LICENSE`。jieba 词典和 HMM 数据为 MIT，署名和许可见 `JIEBA-LICENSE.txt`。[字体上游](https://github.com/notofonts/noto-cjk) · [词典版本](https://github.com/chthollyphile/folia-major/blob/v0.8.2/dev/icuFolia/jieba/README.md) |
| 雾笺雨滴与笔顺 | 雨滴衍生代码保留 SardineFish 的 MIT（`RAINDROP-LICENSE.txt`）。AnimCJK 笔顺按指定提交和哈希转换，APL 授权文本、COPYING、NOTICE 及转换日期在 `licenses/nebbia-strokes/`。[笔顺来源及转换](https://github.com/chthollyphile/folia-major/blob/v0.8.2/dev/nebbia/nebbiaStrokesPlugin.mjs) |
| 可选本地分析权重 | Beat This! 为 JKU Linz，HTDemucs 为 Meta 及相关转换贡献者，模型来源与 MIT 许可随上游清单记录。下载使用固定哈希。[模型及转换信息](https://github.com/chthollyphile/folia-major/blob/v0.8.2/shared/modelManifest.json) |

构建对应源码时在本仓库运行 `python internal/stageweb/build.py`。构建脚本按提交和 SHA-256 校验源码归档，使用该提交的依赖锁、资产许可与本仓库中的改动。发行工作流将固定上游源码归档附到同一草稿，宿主和适配源码随本项目版本标签提供。软件图形后端沿用上游的排版与运镜，使用低分辨率背景快照、简化的辉光和浏览器缓存的浮名字块。正常硬件路径使用上游场景绘制。

舞台沿用 MyGo 已依赖的 go-text/typesetting v0.3.5 识别 Unicode 字素边界，Copyright 2021 The go-text authors，许可为 `Unlicense OR BSD-3-Clause`。[go-text/typesetting 许可](https://github.com/go-text/typesetting/blob/v0.3.5/LICENSE)

## 与 AGPL-3.0 的组合

本项目是 AGPL-3.0。GPL-3.0 第 13 节允许把 GPL-3.0 作品与 AGPL-3.0 作品链接或组合为一件作品并分发；组合作品整体按 AGPL-3.0 分发，AGPL-3.0 第 13 节的网络条款适用于整个组合。上述宽松许可依赖与 AGPL-3.0 兼容。

**分发义务（待发版检查）**：发布安装包时需随附本声明与 GPL-3.0 全文或其链接，并向接收者提供对应源码的获取方式——本项目源码，以及 `NeteaseCloudMusic-Audio-Recognize-Reverse` 上述固定版本的源码。具体发行 bundled 内容与源码提供方式在发版检查时核对；本次任务不构建、不发布安装包。
