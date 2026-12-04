---
title: "semantic"
overview_updated: "2026-12-04"
source_hash: "git:2800cba0120cdaf44b9c20fb63a055cb346d5ec1"
lifecycle: active
---

<!-- sbectrum:overview -->

语义源码检索与本机向量索引。LoadSemantic 从全局 ~/.sbectrum/config.toml 在默认配置上应用可选 semantic 表并校验服务；SetEndpoint 修改端点、模型和 key_env，并保留其他配置键。两个服务的端点与模型默认留空，建索引和检索时按实际使用的服务检查 URL 与模型。默认密钥变量按用途命名为 SBEC_EMBEDDING_API_KEY 和 SBEC_JUDGE_API_KEY。API key 优先读取非空进程环境，再读全局 .env；秘密读写在 global_env.go。SetJudge 保存精排开关，SetIndexSync 保存默认关闭的全局 semantic.update_on_sync。updateIndexOnSync 仅在显式开启时检查并增量更新已有、身份匹配的索引，不首次建立或重建；关闭时不扫描源码或读取 key。扫描范围共用 Scan，按源码与文件文档概述的合并 hash 增量分块；每个 chunk 嵌入前加上文件路径与概述，chunks.json 仍存原始源码供 judge 定位锚点。批量嵌入后保存索引元数据；批次失败保留完成文件供续跑。索引记录 endpoint、model 和分块参数，服务改变或旧索引缺 endpoint 时要求重建。GetIndexStatus 返回索引计数、陈旧文件、服务配置、key 来源、update_on_sync 与 rebuild_required，不返回秘密。Where 接受重复路径范围并在外发前校验仓库相对文件、目录与 glob；多个范围取并集。检查向量身份后嵌入查询，按文件最佳 chunk 排名，先过滤范围再截取候选深度与 judge。

<!-- sbectrum:notes -->
