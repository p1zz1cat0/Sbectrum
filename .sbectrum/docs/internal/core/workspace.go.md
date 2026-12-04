---
title: "workspace"
source_hash: "git:1ce2428d360f2a225a5c5c1da8f11bb7b5376228"
overview_updated: "2026-12-04"
lifecycle: "active"
---

<!-- sbectrum:overview -->

工作区定位、初始化、领域配置与源码路径扫描。Init 创建 .sbectrum（docs / features / guides / attachments / orphans）与 config.toml（经共享 TOML 写入，写 `configSchema`），优先 Sources，否则整仓，已初始化时返回带 `ErrAlreadyInitialized` 的相对错误；Locate 向上找最近工作区，错误不暴露调用目录绝对路径。checkConfigSchema 是仓库配置的磁盘契约闸门：schema 缺失、不是整数或不等于 `configSchema` 都报错，理由是那条字段的含义猜不出来（新版 sbec 可能已给相邻键新含义）；它挂在 readConfigMap 上，所以每个仓库配置读取者都过闸，不只是 LoadConfig。LoadConfig 只读 TOML、无 JSON 回退，校验源码根，不理解或校验 GUI theme 段。Scan 遍历并排序路径，多个源码根重叠时去重，跳过默认忽略目录、符号链接与不支持扩展名，不读取源码正文或 hash。HashFile 复用 hashBytes，是 git 不可用时的回退；默认身份由 sourcehash.go 的 SourceHashes 提供 git blob id。ValidateSourcePath 校验相对路径、源根、扩展名。原子写入包装器调用 storage.WriteAtomic，普通内容 0644、秘密文件可用 0600。

<!-- sbectrum:notes -->
