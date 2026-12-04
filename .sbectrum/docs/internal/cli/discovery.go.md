---
title: "discovery"
overview_updated: "2026-12-04"
source_hash: "git:ce0c2323ff01e02623bf8d6ac458219e6f7d401d"
created: "2026-12-04"
lifecycle: "active"
---

<!-- sbectrum:overview -->

只读命令 `list`、`query`、`find` 和 `where` 的参数与文本输出。`list files`（含 `--stale`）和 `list orphans` 每行输出一条相对 CWD 的 POSIX 路径；`list features` 与 `list guides` 输出相对路径、状态/进度、非默认 lifecycle 与标题；空结果时 stdout 为空。`query` 支持 `-` 与管道 stdin，逐项尽力而为输出有效目标并汇总失败项（有失败返回退出码 1）。`where` 规范化 `--path` 输入，去掉排名编号并输出 `<relpath>  <score:.3f>`。

<!-- sbectrum:notes -->
