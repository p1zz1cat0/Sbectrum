---
title: "package-release"
overview_updated: "2026-12-04"
source_hash: "git:3f3238eed579c63c819d5216d038cbe357d2570e"
created: "2026-10-07"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

构建 macOS 与 Linux 的 arm64／x64 共享 CLI，写入版本，生成每个平台的 SHA-256 并随版本发布第三方声明。先落地完整的不可变版本目录，再切换 stable.txt。GitHub Release 模式复用四平台构建，独立输出压缩包和对应的归档校验文件。

<!-- sbectrum:notes -->
