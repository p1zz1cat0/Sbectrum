---
title: "query"
source_hash: "git:f8e766850bd78660f376ed1810f9bd4620a8f623"
overview_updated: "2026-12-04"
lifecycle: "active"
---

<!-- sbectrum:overview -->

Builds file, feature, guide and orphan read models. Source queries accept source paths or `.sbectrum/docs/<source>.md`, compute documented freshness from git blob ids (content sha256 outside git) and list active covering guides and features by title only; a file query does not include their bodies. It also returns affects, source sections, and current feature references in displayed text. Direct feature queries return SPEC, README and selected handoffs; --all selects history, and explicit README/handoff paths can be queried independently. Registry listing retains lifecycle filtering, logical feature identities and checkbox progress projections; find searches names and titles without reading source bodies or computing hashes. Historical handoffs contribute references only with --all; source text remains unchanged.

<!-- sbectrum:notes -->

- `ListFiles` 与 `Find` 先通过 `docIndex` 一次性列出已有文档再按集合读取，避免对未文档化源码逐一 stat；`ListFiles` 经 `SourceHashes.Warm` 批量预热 active 文档的源码 hash。
- `query` 直接 `ReadMarkdown` 目标文档并将已读结果传给 `fileAffectsFor`，避免多余 stat 与重复读盘。
