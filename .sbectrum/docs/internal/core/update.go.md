---
title: "update"
source_hash: "git:6e858624d2f7b2b1658e6a11042c970c0072e542"
created: "2026-12-03"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

共享 CLI 原地更新。从 HTTPS 静态发布目录读取稳定版或显式版本，按平台选单个二进制，以 SHA-256 校验。默认禁止降级。只允许发布版更新全局 bin 中正在运行的 sbec。验证后在 bin 目录锁内重新检查目标身份，再同目录原子替换。

<!-- sbectrum:notes -->
