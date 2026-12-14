---
title: "sync"
overview_updated: "2026-12-14"
source_hash: "git:64b7b02238905c2f4e5a394266965731aaf1757b"
lifecycle: active
---

sync 的有序管线和 Git rename 检测。先扫描源路径，再以复制的临时 Git index 识别工作区 rename，并结合近期已提交 rename 跟随文档、decision / feature / guide 的 affects 与文件文档 affects 的路径（只改路径，why 不变）；临时 index 只用来检测 rename。源码消失（或改名目标已有文档）的孤儿文档：文件与 HEAD 一致、git 能找回时直接删除，否则（未提交改动、未跟踪、非 git）留在原处并给一条 warning。空概述／笔记文档清理，再只对源码仍在扫描内、有 active 文档的源码取一次身份（git blob id；非 git 时内容 hash）报 stale，不刷新 source_hash，也不写任何日期。最后检查文档附件、文档 affects 与 registry affects 断链（guide 的目录边界同样检查存在，feature 路径用 `recordRelPath` 输出真实 SPEC 路径）。移动、删除的孤儿与空文档路径经 stageChanged（`git ls-files --modified --others` 过滤后 `git add -A`）暂存，git 把移动显示为一条 rename；暂存失败只记 warning。产出排序报告。文档管线完成后按仓库级 `semantic.update_on_sync` 授权增量更新已有索引，成功时报告增加可选 index；索引错误只追加 warnings，保留已完成的文档同步，关闭时不增加源码 hash 工作。扫描不提前 hash；Git rename 仍按自身需要读取工作树与历史。移动冲突时旧文档按孤儿处理，空父目录仅在文档区清理。
