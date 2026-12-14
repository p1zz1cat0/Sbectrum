---
title: "workspace"
source_hash: "git:0021432b2d86f1f009f7ca1c750b4daca87d1c59"
overview_updated: "2026-12-14"
lifecycle: "active"
---

工作区定位、初始化、领域配置与源码路径扫描。Init 创建 .sbectrum（docs / features / guides / attachments）与 config.toml（经共享 TOML 写入，写 `configSchema` 与默认 `include`），优先 Sources，否则整仓，已初始化时返回带 `ErrAlreadyInitialized` 的相对错误；Locate 向上找最近工作区，错误不暴露调用目录绝对路径。checkConfigSchema 是仓库配置的磁盘契约闸门：schema 缺失、不是整数或不等于 `configSchema` 都报错，理由是那条字段的含义猜不出来（新版 sbec 可能已给相邻键新含义）；它挂在 readConfigMap 上，所以每个仓库配置读取者都过闸，不只是 LoadConfig。LoadConfig 只读 TOML、无 JSON 回退，校验源码根与 `include`（每项必须是 `*.<后缀>`，后缀不含 `.`，因为 `filepath.Ext` 只取最后一段，`*.d.ts` 永远匹配不到；不区分大小写；缺省用 `defaultInclude`，空列表报错），不理解或校验 GUI theme 段。Scan 遍历并排序路径，多个源码根重叠时去重，跳过默认忽略目录、符号链接与不在 `include` 内的扩展名，不读取源码正文或 hash。HashFile 复用 hashBytes，是 git 不可用时的回退；默认身份由 sourcehash.go 的 SourceHashes 提供 git blob id。ValidateSourcePath 校验相对路径、源根、`include` 扩展名。原子写入包装器调用 storage.WriteAtomic，普通内容 0644、秘密文件可用 0600。
