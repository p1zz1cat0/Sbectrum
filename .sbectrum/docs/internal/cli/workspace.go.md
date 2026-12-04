---
title: "workspace"
overview_updated: "2026-12-04"
source_hash: "git:af1836968c4e9c105c0b12424e87d8fd7ebbe993"
created: "2026-12-04"
lifecycle: "active"
---

<!-- sbectrum:overview -->

工作区命令 `init`、`sync`、`status` 和 `affects` 的参数与文本回执。Init 输出相对 CWD 的 `Initialized .../.sbectrum/` 与 hook 状态（省略默认 `sourceRoots: .`），重复初始化提示 `Already initialized at ...`。Sync 只输出实际发生的变更与断链（无变更时输出 `up to date`），警告走 stderr。Status 输出两行英文摘要（`files N · stale N · orphans N` 与 `features N · in-progress N`）并保留 `--quiet`。Affects check 与 hook 输出相对 CWD 的路径。

<!-- sbectrum:notes -->
