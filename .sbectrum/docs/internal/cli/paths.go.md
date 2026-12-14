---
title: "paths"
source_hash: "git:fdbeece2706372939a7f05fba3598a02b8fed3c2"
created: "2026-12-04"
lifecycle: active
old: true
---

<!-- sbectrum:overview -->

Shared CLI path and target handling for workspace commands. `collectTargets` reads positional arguments, `-` placeholders, and piped stdin lines while skipping empty lines. `resolveInputPath` and `resolveWherePaths` normalize CWD-relative, repo-root-relative, and absolute inputs to repository-relative POSIX paths. `relPOSIX` and `relFromAbs` format workspace outputs relative to CWD, and `sanitizeWorkspacePaths` replaces workspace absolute paths in error text with CWD-relative POSIX paths.

<!-- sbectrum:notes -->
