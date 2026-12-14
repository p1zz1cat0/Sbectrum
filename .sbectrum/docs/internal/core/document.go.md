---
title: "document"
source_hash: "git:2a1bbc60bb511eeaa35f03c1e6384e076abdc4d3"
overview_updated: "2026-12-14"
lifecycle: active
created: "2026-10-05"
---

Reads Markdown, edits frontmatter and splits file documentation. ReadMarkdown separates YAML and body, checks duplicate owned keys with a bit set and parses metadata such as dates, affects and attachments; affects.go parses affects entries, which can include why for file docs. Metadata reads scalar fields in a single pass and splits lines when it reaches an affects or attachments block. Unknown frontmatter keys stay unchanged. updateScalar and updateList edit only their target key. renderMarkdown ends each file with one newline. Empty YAML creates no frontmatter block, so a feature README stays plain Markdown. A file doc body is one free text, the overview. Sentinel, SplitParts and JoinParts manage only the feature goal/progress parts. namedParts reads entry parts for JSON. docText returns the visible overview; in a legacy sentinel body it takes only the overview part, so notes never show as overview. BodyEmpty reads the full visible body, so a legacy doc with only notes is not empty (sync deletes empty docs). today is replaceable in tests; confirm and new use it, while sync does not write dates. CheckboxProgress and listMarkdown support reads.
