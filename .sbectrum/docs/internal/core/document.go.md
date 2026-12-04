---
title: "document"
source_hash: "git:61a32303e557938d41d1ed3fb66e3ca392b2061b"
overview_updated: "2026-12-04"
lifecycle: active
created: "2026-10-05"
---

<!-- sbectrum:overview -->

Reads Markdown, edits frontmatter and splits file documentation. ReadMarkdown separates YAML and body, checks duplicate owned keys with a bit set and parses metadata such as dates, affects and attachments; affects.go parses affects entries, which can include why for file docs. Metadata reads scalar fields in a single pass and splits lines when it reaches an affects or attachments block. Unknown frontmatter keys stay unchanged. updateScalar and updateList edit only their target key. renderMarkdown ends each file with one newline. Empty YAML creates no frontmatter block, so a feature README stays plain Markdown. Sentinel, SplitParts and JoinParts manage the file doc overview/notes and feature goal/progress parts. DocParts and DocBody wrap file docs. namedParts reads entry parts for JSON. docText removes comments from visible text, and BodyEmpty uses it to find an empty document. today is replaceable in tests; confirm and new use it, while sync does not write dates. CheckboxProgress and listMarkdown support reads.

<!-- sbectrum:notes -->
