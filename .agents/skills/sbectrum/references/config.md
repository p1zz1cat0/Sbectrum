# 配置与语义索引

## 配置放在哪

- 仓库的 `.sbectrum/config.toml`：扫描范围（`source_roots`、`include`、`ignore`）。`include` 每项写成 `*.<后缀>`（如 `"*.ts"`），省略时用内置的默认后缀列表。
- 个人的 `~/.sbectrum/config.toml`：语义检索设置，以及旧文档格式迁移开关 `legacy_notes`（为 `true` 时 `confirm` 才原样保留旧 sentinel 文档）。
- 编辑 TOML 时保留无关的注释和键。

## 语义索引

```sh
sbec index status                       # 有没有索引、是否过期、key 从哪来（env / file / missing）
sbec index build | update               # 建立 / 增量更新：会把扫描到的代码发给 embedding 服务
sbec index configure embedding|judge [--endpoint URL] [--model ID] [--key-env NAME]
sbec index key embedding|judge          # 从 stdin 读 key，存进 ~/.sbectrum/.env；空输入删除
sbec index sync on|off                  # sync 时顺便增量更新已有索引（全局开关，默认关）
```

`build`、`update`、`sync on` 都会把代码发出去，由用户决定。`where` 在 stderr 报 `semantic index is out of date` 时提一句，更新也留给用户。

key 不要放进命令行参数、配置文件或文档，也不要读或打印 `.env`。
