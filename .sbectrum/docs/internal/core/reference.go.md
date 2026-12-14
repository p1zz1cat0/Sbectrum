---
title: "reference"
source_hash: "git:44ffa241d1820e5c7cc998de4fc036f81895b4cd"
overview_updated: "2026-12-03"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

Resolves explicit feature id tokens from displayed Markdown into current title, lifecycle and status, or nonblocking warnings. Skips fenced and indented code, code spans, HTML comments and escaped markers. Deduplicates tokens, reads feature records once, and never recursively queries bodies or changes state. Native feature documents are scanned separately so one document cannot open a code span or fence in another.

<!-- sbectrum:notes -->
