---
title: "sync"
overview_updated: "2026-12-04"
source_hash: "git:07da16c4ffc342cd79857e92ef87012638923315"
lifecycle: active
---

<!-- sbectrum:overview -->

sync 的有序管线和 Git rename 检测。先扫描源路径，再以复制的临时 Git index 识别工作区 rename，并结合近期已提交 rename 跟随文档、decision / feature / guide 的 affects 与文件文档 affects 的路径（只改路径，why 不变）；真实 index 不被修改。消失源码的文档移入 orphans，空概述／笔记文档清理，再只对仍有 active 文档的源码取一次身份（git blob id；非 git 时内容 hash）报 stale，不刷新 source_hash，也不写任何日期。最后检查文档附件、文档 affects 与 registry affects 断链（guide 的目录边界同样检查存在，feature 路径用 `recordRelPath` 输出真实 SPEC 路径），产出排序报告。文档管线完成后按仓库级 `semantic.update_on_sync` 授权增量更新已有索引，成功时报告增加可选 index；索引错误只追加 warnings，保留已完成的文档同步，关闭时不增加源码 hash 工作。扫描不提前 hash；Git rename 仍按自身需要读取工作树与历史。移动冲突保留旧文档为 orphan，空父目录仅在文档区清理。

<!-- sbectrum:notes -->

- rename 与 orphan 处理之后，空文档清理、active stale 检查（经 `SourceHashes.Warm` 批量预热）与文件文档断链检查合并为单次 `.sbectrum/docs` 遍历与单次 `ReadMarkdown`。
- 非 Git 工作区跳过 `worktreeRenames` 与 `committedRenames` 子进程调用。
