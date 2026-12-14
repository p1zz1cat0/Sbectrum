---
title: "registry"
source_hash: "git:b490f5a4bd5ea10c15e51575bb04a2509a908a9e"
overview_updated: "2026-12-07"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

Defines feature and guide registry identities, frontmatter conversion, creation, reference resolution and property edits. Records rejects retired registry kinds, while their historical files remain untouched. Feature directory enumeration and loading delegate to feature.go; feature metadata mutations target SPEC while its logical .md identity remains compatible. New features create SPEC and README and refuse an existing unregistered destination directory with a repo-relative error; handoff child edits only change lifecycle and reject activation when another snapshot is active. Records excludes README and handoff children, so list, find, sync and related queries share one feature identity. During sync, each registry list is scanned once for all renames. Updated affects lists stay sorted and unique. Existing Markdown surgery preserves unknown frontmatter and unrelated body text. NewRecordBody confirms new guides and feature SPEC and README files, including empty skeletons. If confirmation fails, it removes the files from that creation. EditTarget accepts source paths, `.sbectrum/docs/<source>.md`, or registry refs, changes metadata and preserves source_hash. Record adds current references to its read model without changing stored metadata or list/find behavior.

<!-- sbectrum:notes -->
