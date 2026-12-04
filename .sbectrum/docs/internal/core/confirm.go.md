---
title: "confirm"
source_hash: "git:09ec34cba8bc07e017f92cb93282cfa75a917b16"
overview_updated: "2026-12-04"
lifecycle: "active"
---

<!-- sbectrum:overview -->

Validates every requested document before writing a batch, preserves unknown frontmatter, normalizes dates and updates source_hash only for active source documentation, writing the git blob id (or a content sha256 outside git). Accepts CWD-relative, repo-root-relative, and absolute paths, and `ChangedDocs` collects added or modified confirmable `.sbectrum/` Markdown files from the Git index and working tree without touching unmodified stale docs. Active file docs also strictly validate sbec:section markers in their source files and reject the batch on malformed, nested, unclosed, orphan or mismatched markers. File docs require overview/notes sentinels. Native feature SPEC uses free Markdown and validates its title, status, lifecycle and affects metadata. README rejects frontmatter. Handoffs require title/lifecycle without feature status or affects and reject multiple active snapshots. Confirmation accepts physical feature child paths. A file doc affects distinct regular repository files other than its source, without symbolic links or Git metadata.

<!-- sbectrum:notes -->

- 确认直接编辑的文档由编辑者发起。Core 自动确认时只处理本次创建的文档。元数据编辑和后台刷新保留原有确认状态。
