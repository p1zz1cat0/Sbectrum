---
title: "global_config"
source_hash: "git:29b04a3d92c69b0dddbda135799e6b49081c1a13"
created: "2026-10-07"
lifecycle: "active"
---

<!-- sbectrum:overview -->

个人配置的全局目录与 TOML 读写入口。默认 ~/.sbectrum，SBECTRUM_HOME 必须是绝对路径，供隔离自动化使用。只读缺失 config.toml 时返回空 map；写入建立真实目录、拒绝目录 symlink、收紧到 0700，append-only 补 .env 与 .env.lock 的 .gitignore，再调用共享无损 TOML writer。不会读取仓库个人设置作为覆盖，也不会创建 watcher 或网络请求。

<!-- sbectrum:notes -->
