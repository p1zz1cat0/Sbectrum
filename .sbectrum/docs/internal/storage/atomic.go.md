---
title: "atomic"
source_hash: "git:6cbf3100ceeddea9d9f87705faf0f38a13027bec"
lifecycle: active
old: true
---

<!-- sbectrum:overview -->

Core 与 GUI bridge 共用的文件写入原语。WriteAtomic 在目标同目录创建临时文件，设置调用方指定权限、写入、fsync、关闭并 rename 到目标，退出时清理临时文件。只管字节和权限，不理解工作区字段、文档或 GUI 呈现。

<!-- sbectrum:notes -->
