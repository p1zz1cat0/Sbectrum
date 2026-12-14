---
title: "records"
overview_updated: "2026-12-04"
source_hash: "git:77c0ec960cadca50d2b8bde4d9f28a1cc15feb3f"
created: "2026-12-04"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

文档写入命令的参数与文本回执。`new feature`、`new guide` 和 `new handoff` 可用 `--body` 从 stdin 写初始 Markdown，Core 写入并确认新文档，输出 `created · <relpath>`。`edit` 支持多目标与 `-`/管道 stdin，只修改元数据并保留确认状态。`confirm` 支持 `--changed`（收集 Git 新增或修改的 `.sbectrum/` 文档）与 `-`/管道 stdin。批量 `confirm` 和 `edit` 逐项尽力而为：全部成功输出 `confirmed N` / `updated N`，有失败时逐项输出相对路径与原因并以退出码 1 返回。

<!-- sbectrum:notes -->
