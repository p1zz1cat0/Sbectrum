---
title: "affects"
overview_updated: "2026-12-04"
source_hash: "git:893c4d5018e27236240e3ae332b89216a4a6f47f"
created: "2026-11-24"
lifecycle: "active"
---

<!-- sbectrum:overview -->

文件文档的 `affects`：这个文件影响的其他文件，负责解析、校验、展示、改名跟随与提交检查。parseAffects 读列表，项是裸路径或 `- path:` 开头、缩进 `why:` 补充的块，Metadata.Affects 只留路径（registry 条目照旧用它），DocAffects 带 why；checkDocAffects / checkAffectPath 给 confirm 校验：路径是仓库内的普通文件（扫描范围外也可），不能是自己、目录、符号链接或 Git 元数据，不能重复。docAffects 读出全部 active 文件文档的 affects；fileAffects 给 query 先列声明的，再列其他文档指向本文件的（incoming，按路径排序）。rewriteDocAffects 由 sync 在 rename 时调用，只改 affects 段里的路径（裸路径项或 path 行）。

CheckAffects 经 stagedFiles 读暂存区（`git diff --cached --raw`）；子模块指针变化（mode 160000）在子模块检出里展开为两次提交之间改动的文件（新加子模块用 ls-tree 取全部），加上子模块路径前缀，未检出时只留路径，只展开一层。对带 why 的项，两端只有一端暂存时给一条 AffectWarning，同一对文件只报一次，结果排序。InstallHookStatus 写 pre-commit（只含 HookLine，永不阻止提交）并返回结构化状态、路径与提示；InstallHook 复用它并在工作区内输出仓库相对路径，已有其他 pre-commit 或设置了 core.hooksPath 时不写并返回手动添加行，不在 Git 里返回错误。

<!-- sbectrum:notes -->

- 检查不存任何状态：一次提交就是「一起改」的边界，所以 bound 的 baseline、pending、锁和 reset 都不需要。分批提交会误提醒一次，这是接受的代价。
- 字段名与 decision 的 `affects` 统一，不叫 links：同一个概念两种名字容易混。
- why 用块状写法而不是 attachments 的 `{path: …, title: …}` 行内写法：行内写法按逗号切字段，why 里有逗号就坏。
- `readDocAffects` 复用 4KB 前缀缓冲仅读 frontmatter，未出现 `affects` 时跳过 YAML 解析与正文读取；`fileAffectsFor` 复用 `query` 已读的目标文档，避免二次读盘。
