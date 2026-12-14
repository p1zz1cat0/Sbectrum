# THIRDPARTY

本仓库里改写、内嵌或依赖的第三方材料：借来的**文本**、借来的**资产**、借来的**算法**，以及壳里直接使用的**包**。每种都要写清来源、许可证、落点，以及我们改了什么。

改动本表列出的任何「落点」时，同批更新对应条目；新增借用时先加条目再写文本。

## goldmark（Markdown 管道预览）

- 仓库：<https://github.com/yuin/goldmark>；module `github.com/yuin/goldmark`，固定 `v1.8.6`。
- 许可证：MIT，Copyright (c) 2019 Yusuke Inuzuka；原文随 skill 的 THIRDPARTY.md 分发。
- 落点：`internal/core/markdown.go`、`go.mod` / `go.sum`。未修改上游源码；使用 CommonMark 与内置 GFM（表格、任务列表、删除线等），Go 侧渲染后供 ask / serve 共用，不加载远程脚本；保留默认安全渲染，不开启 WithUnsafe。

```text
MIT License

Copyright (c) 2019 Yusuke Inuzuka

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## mygo（GUI/desktop 依赖，fork）

- 仓库：<https://github.com/egoist/mygo>；module `github.com/egoist/mygo`，基于 `v0.6.3`。`GUI/desktop/go.mod` 用 `replace` 指向 fork <https://github.com/p1zz1cat0/mygo>（分支 `sbectrum`，tag `v0.6.4-sbectrum.1`）。
- 许可证：MIT，Copyright (c) 2026 MyGo contributors。
- 落点：`GUI/desktop/go.mod` / `go.sum`。fork 只改了 `ui/text_layout.go`（`TextShape.LineHeight`）与 `ui/richtext`（`Theme.LineHeight`、`Theme.ParagraphSpacing` 及测试），让富文本编辑态有行高与段距；上游支持后去掉 `replace`。

## go-toml-edit（CLI 依赖）

- 仓库：<https://github.com/stricttools/go-toml-edit>；module 路径 `github.com/smm-h/go-toml-edit`，固定 `v0.4.3`。
- 许可证：MIT，Copyright (c) 2026 the go-toml-edit contributors；原文如下，随 skill 的 THIRDPARTY.md 分发。
- 落点：`internal/core/config_toml.go` 的 TOML 读取与局部 AST 编辑，`go.mod` / `go.sum`。未修改上游代码；不用整体 Format、不用上游 WriteFile，落盘继续复用项目 storage。库的非测试源码只依赖标准库；BurntSushi/toml 与 toml-test 是上游测试依赖，不进入生产调用图。

```text
MIT License

Copyright (c) 2026 the go-toml-edit contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## PierreDiffsSwift（壳依赖）

- 仓库：<https://github.com/jamesrochabrun/PierreDiffsSwift>
- 许可证：MIT（Copyright (c) 2026 James Rochabrun）
- 我们怎么用：Xcode 工程的 SPM 依赖，`upToNextMajorVersion` from `1.2.4`（上游 README 提到的 1.3.0 没有打 tag）。落点 `GUI/Sbectrum/Sbectrum/Features/Reading/Diffs.swift` 的 `DiffPane`，包本身与 Shiki 的 JS bundle 随 app 一起分发（`Contents/Resources/PierreDiffsSwift_PierreDiffsSwift.bundle`）。
- 它的上游：包内 pin 了 `@pierre/diffs` 1.3.5 与 `shiki` / `@shikijs/themes` / `@shikijs/transformers` 4.4.1（见包内 `docs/upstream-pierre-diffs.md`）；这些 JS 依赖的许可证随包内 bundle 一起分发，本项目不单独改写它们。
- 我们改了什么：没有改它的源码；只加了一层 wrapper。

## Clawd 图集（Anthropic 官方素材，内置）

- 来源：`advaitpaliwal/pet-clawd` 的 `art/clawd-frames/`（仓库 MIT，Copyright (c) 2026 getcompanion-ai）；那份 README 记明这三张图是从 Claude 桌面应用的 ClawdDash 小游戏里提取的**官方 Clawd 像素素材**，并标注「internal/reference use」。
- 落点：`GUI/Sbectrum/Sbectrum/Resources/PetArt/`，mygo 新壳嵌入一份相同的副本 `GUI/desktop/petart/`（`pets.go` 用 go:embed 读取）—— 官方 app 版 `clawd-running.gif`（走路 20 帧）、`clawd-waiting.gif`（潜伏 67 帧）、`clawd-review.gif`（放大镜 113 帧）、`clawd-done.gif`（挥手 17 帧）、`clawd-still.png`（静止帧，给减弱动效），加上由 ClawdDash 图集转换而来的 `clawd-reject_failed.gif`（恼火 49 帧）；前者只改名，后者用一次性 `sheet2gif` 由 `art/clawd-frames/annoyed-sprite.png` 切片写成 GIF，源表不再保留。
- 声明与条款：`GUI/Sbectrum/Sbectrum/Resources/PetArt/NOTICE.md` —— Clawd 形象属 Anthropic；本项目是非官方粉丝项目、不隶属也不被认可；**个人、非商用、不再分发**；权利人要求即删（删目录即自动回退 LED 转盘）。
- 风险是知情的：官方素材没有给出可供第三方分发的许可证，项目所有者明确选择携带它；记录见决策 `0004-clawd`（推翻 `0003-vendor`）。
- 另一支同题材项目 `rullerzhou-afk/clawd-on-desk`（代码 AGPL-3.0，**美术 All Rights Reserved**）的素材仍然**不使用**：它的 `assets/LICENSE` 明文禁止复制与再分发，连署名都不构成许可。

## streamdown（已重写为 Swift 包）

- 上游：<https://github.com/lobehub/streamdown> v1.4.0（用户的 fork `p1zz1cat0/streamdown` 与上游**零差异**，是整仓镜像，因此引用上游）；其中补全开放尾块的 `remend` 来自 <https://github.com/vercel/streamdown> 的 `packages/remend` v1.3.1。
- 许可证：**MIT（Copyright (c) 2023 LobeHub）** + **Apache-2.0（Copyright 2023 Vercel, Inc.）**。两份原文随包保留：`GUI/RuntimeSupport/Licenses/streamdown-MIT.txt`、`GUI/RuntimeSupport/Licenses/remend-Apache-2.0.txt`。
- 我们怎么用：**按机制逐文件重写为 Swift**（不是逐行复制，但结构、参数表与判断顺序刻意保持可与上游对照），落点 `GUI/RuntimeSupport`（SwiftPM 包 `RuntimeSupport`；模块 `Streamdown` 纯引擎 + `StreamdownUI` SwiftUI 渲染层；零第三方依赖）。对照：

| 上游 | Swift 落点 |
|---|---|
| `src/blockLexer.ts` | `Sources/Streamdown/BlockStreamLexer.swift`；配套 `MarkdownBlockScanner.swift` 是自写的行式块扫描器（替代 marked 的 tokenizer） |
| `src/useSmoothStreamContent.ts` | `Sources/Streamdown/StreamContentSmoother.swift` |
| `src/useStreamQueue.ts` | `Sources/Streamdown/StreamQueue.swift` |
| `src/streamAnimationMeta.ts` | `Sources/Streamdown/StreamAnimationMeta.swift` |
| `src/fenceState.ts` | `Sources/Streamdown/FenceState.swift` |
| `src/latex.ts`（仅 `findIncompleteFormula` / `isLastFormulaRenderable`） | `Sources/Streamdown/LatexGuard.swift` |
| `src/Streamdown.tsx` + `StreamTail.tsx` + `rehypeStreamAnimated.ts` + `styles.tsx` | `Sources/StreamdownUI/`（模型、块视图、逐字/逐词淡入、`streamFadeDuration`） |
| `remend` 的 `scan.ts` / `utils.ts` / `patterns.ts` / 全部 handler / `index.ts` | `Sources/Streamdown/Remend/**` |

- 我们改了什么：
  - 索引单位从 UTF-16 code unit 换成 `Character`（字素簇）：emoji 与组合字符不会被切开。
  - 分块从 marked 的 tokenizer 换成自写行式扫描器：只对齐 `blockLexer.ts` 需要的块边界语义（空行块、可冻结类型）；简化取舍见 sbec 决策 `0010-swift-runtimesupport-streamdown`。
  - `latex.ts` 只移植守卫（不做 629 行预处理套件）；KaTeX 试渲染改为「保守 + 可注入 validate」。
  - profiler 不移植；`preprocess` / `components` 等 props 面不做。

## Jost

- 来源：用户提供的 `Jost.zip`；Copyright 2020 The Jost Project Authors (https://github.com/indestructible-type)。
- 许可证：SIL Open Font License 1.1；完整原文随包保留在 `GUI/Sbectrum/Sbectrum/Resources/Fonts/Jost-OFL.txt`。
- 使用：未修改的 Regular、SemiBold、Bold 与对应 Italic 静态 TTF，作为阅读标题与默认正文的字体；界面控件继续使用 SF Pro。仅在进程内注册，不安装到用户或系统字体目录。
- 中文等未覆盖字形由 macOS 回退；代码、路径与哈希使用系统等宽字体。

## Lucide icons

Navigation and auxiliary control icons are unchanged SVGs from [Lucide](https://github.com/lucide-icons/lucide/tree/5a92b9ba262de5bf10e864219883267672c05db8/icons), pinned to `5a92b9ba262de5bf10e864219883267672c05db8`. Licenses (ISC and applicable Feather MIT notices) are bundled in `GUI/Sbectrum/Sbectrum/Resources/IconLicenses/Lucide-LICENSE.txt`. `GUI/desktop/icons.go` embeds Lucide SVG paths too, unchanged, drawn in the color of the text.
