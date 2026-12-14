---
title: "markdown"
overview_updated: "2026-10-14"
source_hash: "git:cd3ba9a273a70f374265ce6a846780b5ac84de08"
created: "2026-10-14"
lifecycle: active
old: true
---

<!-- sbectrum:overview -->

ask 与 serve 共用的 Go 侧 Markdown 渲染。renderMarkdownHTML 使用 goldmark 的 CommonMark + GFM 默认安全渲染，通过代码节点 renderer 为围栏和缩进代码块生成源码行号；围栏的完整 info 显示在块顶部，首个语言标记仍保留为 language-* 类。writeMarkdownCSS 提供内嵌共用样式，代码块保留原有缩进和换行，长行及连续长字符串按可用宽度自动折行，续行不另编号。MarkdownHandler 只提供文档根页与样式，不暴露工作区路由；ServeMarkdown 经共用 listenWeb 监听所有 IPv4 接口（0 自动分配），成功后通过 ready 给出真实 URL，直到进程停止。文档只在内存中。

<!-- sbectrum:notes -->

模板只接收默认安全模式生成的 HTML；不可开启 WithUnsafe，否则 Markdown 中的脚本可在同源问答页执行。

代码行的原始文本只由 code-line-text 承载；行号用 aria-hidden 的空元素与 CSS 生成，避免混入复制内容和读屏正文。info、语言类与代码正文均经 goldmark Writer 转义，不能直接写入用户输入。
