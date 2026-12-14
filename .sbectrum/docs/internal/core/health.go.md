---
title: "health"
source_hash: "git:40cd3c6396fe15ab889cd18dea021f38c4a33864"
overview_updated: "2026-12-14"
created: "2026-10-10"
lifecycle: "active"
---

提供只读的文档健康报告。Status 聚合这个报告与 feature 概况。孤儿是 docs/ 里源码不在扫描内的文档（orphanDocs，复用健康检查的扫描结果）。NeedsAttention 在有 stale 文档或孤儿时为 true；未文档化文件只作提示。HealthLines 输出带中文标签的计数、有上限的路径与 warning。
