---
title: "confirm"
source_hash: "git:e729fbda12f374b44010a29df534aeab60ffa312"
overview_updated: "2026-12-14"
lifecycle: "active"
---

Validates every requested document before writing a batch, preserves unknown frontmatter, normalizes dates and updates source_hash only for active source documentation, writing the git blob id (or a content sha256 outside git). Accepts CWD-relative, repo-root-relative, and absolute paths, and `ChangedDocs` collects added or modified confirmable `.sbectrum/` Markdown files from the Git index and working tree without touching unmodified stale docs. Active file docs also strictly validate sbec:section markers in their source files and reject the batch on malformed, nested, unclosed, orphan or mismatched markers. File doc bodies are one free text; the legacy overview/notes sentinels are rejected unless the user config sets legacy_notes = true, which keeps such a body verbatim. Native feature SPEC uses free Markdown and validates its title, status, lifecycle and affects metadata. README rejects frontmatter. Handoffs require title/lifecycle without feature status or affects and reject multiple active snapshots. Confirmation accepts physical feature child paths. A file doc affects distinct regular repository files other than its source, without symbolic links or Git metadata.
