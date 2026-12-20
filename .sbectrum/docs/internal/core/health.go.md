提供只读的文档健康报告。Status 聚合这个报告与 feature 概况。孤儿是 docs/ 里源码不在扫描内的文档（orphanDocs，复用健康检查的扫描结果）。NeedsAttention 在有 stale 文档或孤儿时为 true；未文档化文件只作提示。HealthLines 输出带中文标签的计数、有上限的路径与 warning。
