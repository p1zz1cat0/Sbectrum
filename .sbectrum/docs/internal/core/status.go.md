---
title: "status"
source_hash: "git:6076effa663f130550004241ac3b7ad38162e6c6"
overview_updated: "2026-12-03"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

会话开始时的单一只读入口。Status 嵌入 HealthReport，提供文件数、已文档化数、stale、未文档化、孤儿与 warning，并提供 active feature 总数和 in progress 数。它不写入。

<!-- sbectrum:notes -->

- stale 只来自 active 文档，与 `list files --stale` 同源。
