---
title: "global_config"
overview_updated: "2026-12-14"
source_hash: "git:9c0c5153b3063eb9d496ac73ee96bae48e88bc63"
created: "2026-10-07"
lifecycle: "active"
---

个人配置的全局目录与 TOML 读写入口，也读用户级的 legacy_notes 开关（旧 sentinel 文档的迁移期通道），报错写出该文件路径（家目录缩写为 `~`）。默认 ~/.sbectrum，SBECTRUM_HOME 必须是绝对路径，供隔离自动化使用。只读缺失 config.toml 时返回空 map；写入建立真实目录、拒绝目录 symlink、收紧到 0700，append-only 补 .env 与 .env.lock 的 .gitignore，再调用共享无损 TOML writer。不会读取仓库个人设置作为覆盖，也不会创建 watcher 或网络请求。
