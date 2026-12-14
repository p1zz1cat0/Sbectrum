---
title: "feature"
overview_updated: "2026-12-04"
source_hash: "git:6b19b754000e83f81c79ad0caf05d886388c0d4d"
created: "2026-10-11"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

Owns native feature directories: SPEC carries the only feature metadata, README stores reusable knowledge, and handoffs carry per-snapshot lifecycle and free Markdown. Directory entries retain their original logical .md references, while `recordRelPath` resolves repo-relative SPEC/record paths. Readers select one active handoff by default or include history on request, and project legacy goal/progress JSON fields for compatibility. Progress (done/total) counts SPEC checkboxes only; README knowledge and handoff snapshots do not contribute. Explicit migration stages each legacy goal/progress file into a directory without losing unknown metadata or progress text, and reports repo-relative destination errors. Registry creation and snapshot rotation share an ignored local lock. Rotation stages the new snapshot, supersedes the previous active one and confirms the new document. If publication or confirmation fails, it restores the previous snapshot. Handoff bodies are free Markdown.

<!-- sbectrum:notes -->
