---
title: "query"
source_hash: "git:ac23e44f71dcedbf6f1cdfcd043b0cc84ecfaae7"
overview_updated: "2026-12-14"
lifecycle: "active"
---

Builds file, feature, guide and orphan read models; an orphan is a doc under `.sbectrum/docs/` whose source is not in the scan. Source queries accept source paths or `.sbectrum/docs/<source>.md`, compute documented freshness from git blob ids (content sha256 outside git) and list active covering guides and features by title only; a file query does not include their bodies. It also returns affects, source sections, and current feature references in displayed text. Direct feature queries return SPEC, README and selected handoffs; --all selects history, and explicit README/handoff paths can be queried independently. Registry listing retains lifecycle filtering, logical feature identities and checkbox progress projections; find searches names and titles without reading source bodies or computing hashes. Historical handoffs contribute references only with --all; source text remains unchanged.
