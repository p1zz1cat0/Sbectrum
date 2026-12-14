---
title: "sourcehash"
overview_updated: "2026-12-04"
source_hash: "git:9dd05bace145a27cae4507ee22df65600b200a93"
created: "2026-10-27"
lifecycle: active
old: true
---

<!-- sbectrum:overview -->

源码身份查询。`SourceHashes` 一次并发读取 git index（`ls-files -s -z`）与工作树状态（`--no-optional-locks status --porcelain -z`）：未变更的路径直接返回 index 里的 blob id，脏路径与未跟踪路径可由 `Warm` 用单次 `git hash-object --stdin-paths` 批量重算，回退到单文件 `git hash-object`；单文件入口 `SourceHash` 在未设置 Git 环境覆盖时直接调用一次 `git hash-object`；向上扫描未发现有效 `.git` 时跳过子进程、直接回退到内容 sha256。变了什么由 git 回答，hash 只答「现在是什么」，因此一个没变的文件不读正文。

Git 报告的「没变」等于工作树内容等于 index 里的 blob，所以 confirm 时写下的 hash 仍然有效，跳过重算不会漏报 stale。反向不成立：touch 改 mtime 会让 git 误报变化，多算一次 hash，结果仍正确。`ls-files -s -z` 输出相对工作区根的路径，`status --porcelain -z` 输出相对仓库顶层的路径；工作区位于子目录时按工作区前缀裁剪 status 路径。rename 与 copy 记录的第二个源路径会被跳过，目标路径记为脏。

`load` 之后假设文件不再变化。一次命令内成立；调用方若要观察后续修改，新建实例。

<!-- sbectrum:notes -->

- `git hash-object` 不写对象库。只取 id，不污染仓库；`Warm` 用绝对路径喂给 `--stdin-paths` 以兼容子目录工作区，含换行/引号/反斜杠的路径或批处理失败时回退到单文件 `hashObject`，保证错误语义一致。
- 纯 Go 的 `.git` 目录探测在设置 `GIT_DIR` / `GIT_WORK_TREE`（单文件入口还包括 `GIT_CEILING_DIRECTORIES`）时不短路；遇到无效 `.git` 文件时仍能回退到 `HashFile`。
- sha256 前缀与 git 前缀不同，旧文档不会被误判为匹配。
