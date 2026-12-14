---
title: "config_toml"
overview_updated: "2026-10-07"
source_hash: "git:d6e9fb58ee867d7b39f4d92f644818c7be0e0882"
created: "2026-10-06"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

仓库与全局 config.toml 共用的无损读写；作用域由调用方选择。readConfigMap 用 go-toml-edit 解析原文件并读取逻辑 map，没有 config.json 回退；它是仓库配置的唯一读取入口，读完先过 checkConfigSchema（schema 缺失、非整数或不等于 configSchema 即报错），全局配置走 readGlobalConfigMap、不过这道闸门。decodeConfigValues 按现有 JSON tags 递归挑出当前模型拥有的字段再解码（含内嵌 Endpoint 和动态 harness 名），读取时忽略未知配置，未知日期、inf／nan 不经过 JSON。configValues 只将 typed struct 的现有 JSON 字段名投影为 map；原始 TOML map 保留 native 类型，比较显式处理 NaN 以免误改其写法。writeConfigMap／writeConfigFile 重新解析文件、比较原值与目标值，按排序路径只 SetCreate／Delete 变化叶子；表递归处理、动态 key 用 JoinPath 正确引用，变化数组按整体值替换，未变化值保持原始 bytes。输出再次解析合法后复用 storage 原子写入，不整体 Format。

<!-- sbectrum:notes -->
