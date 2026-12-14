---
title: "section"
source_hash: "git:bb0fa393103d213466a55a442e86eca53294874c"
created: "2026-11-27"
lifecycle: active
old: true
---

<!-- sbectrum:overview -->

Parses and validates standalone `sbec:section BEGIN <title>` and `sbec:section END <title>` markers directly from source files. Supports `//` and single-line `/* ... */` comments for Go, Swift, and C/C++/ObjC, and `#` comments for Python, while skipping string literals (including Go backtick raw strings, Python triple-quoted strings, Swift multiline strings, and C++ raw strings) to avoid false matches in test fixtures or templates. Enforces flat (non-nested) pairing with duplicate titles allowed and merged into a single entry's `ranges` list in first-seen order, using 1-based inclusive line ranges covering the marker lines. Used by `Confirm` for strict validation on active file docs and by `Query` for nonblocking navigation maps and warnings.

<!-- sbectrum:notes -->
