---
title: "server"
source_hash: "git:896544f8b5094db7e3876f13ba9819839a7fd868"
overview_updated: "2026-12-03"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

Serves a read-only LAN-accessible HTTP view. Handler lists files, features, guides and orphans at /api/<kind>, with ?all for history, and reuses Query at /api/query/<target>. It renders individual docs, features and guides as JSON. The root page shows the Sbectrum title, scanned files and stale marks. Serve uses listenWeb for IPv4 access and reports the local URL through ready. The server writes no content and remains a fallback viewer.

<!-- sbectrum:notes -->
