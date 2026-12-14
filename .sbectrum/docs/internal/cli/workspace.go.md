---
title: "workspace"
overview_updated: "2026-12-14"
source_hash: "git:8ee9469308ab023d0a73a56bc501d02b9115df7c"
created: "2026-12-04"
lifecycle: "active"
---

工作区命令 `init`、`sync`、`status` 和 `affects` 的参数与文本回执。Init 输出相对 CWD 的 `Initialized .../.sbectrum/` 与 hook 状态（省略默认 `sourceRoots: .`），重复初始化提示 `Already initialized at ...`。Sync 只输出实际发生的变更（`moved`、`removed empty`；删除 git 能找回的孤儿文档不输出）与断链（无变更时输出 `up to date`），警告走 stderr，包括 git 无法找回而保留的孤儿文档。Status 输出两行英文摘要（`files N · stale N · orphans N` 与 `features N · in-progress N`）并保留 `--quiet`。Affects check 先经 StagePairedDocs 暂存已暂存源码的文档并逐行输出 `staged · <doc>`，再输出提醒；它与 hook 都输出相对 CWD 的路径。
