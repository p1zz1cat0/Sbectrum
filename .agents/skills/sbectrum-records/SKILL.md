---
name: sbectrum-records
description: '读写 .sbectrum/ 跨文件记录（feature、SPEC、handoff、guide）时使用。'
---

# Sbectrum records

总纲：**只写让人接着干活所需的信息；禁止复述代码，禁止为自己的取舍辩护。**

不写 whynot（「为什么没选方案 B」）、小设计取舍的心路历程、把代码翻译一遍的实现流水账。只保留目标边界、成立的事实，以及「不知道就会踩坑」的前提约束。

## 命令

```sh
sbec new feature --title "…" [--affects a.go,b.go] [--status planned|in-progress|done] [--body]
sbec new handoff --feature <ref> --title "…" [--body]
sbec new guide --title "…" --affects <目录或文件> [--body]
sbec edit <target>… [--title …] [--status …] [--lifecycle active|superseded|archived] [--link …] [--unlink …]
sbec confirm <file>… | --changed
```

- `new` 动词在前，支持 `--body` 从 stdin 写入初始正文并自动完成校验确认。
- 直接用编辑器改完任何记录正文后，跑 `sbec confirm`；只改状态、关联路径或生命周期时用 `sbec edit`。
- 正文中提到其他条目状态时用 `[[feature:0009]]`（歧义时写 `guides/0001-x.md`），`query` 会自动展开目标当前状态。过时条目用 `sbec edit <ref> --lifecycle superseded`（或 `archived`）退役。

## feature（`.sbectrum/features/NNNN-slug/`）

三类文件职责严格隔离，不要串味：

| 文件 | 只写什么 | 严禁写什么 |
|---|---|---|
| `SPEC.md` | 目标、验收完成标准、明确不做什么 | 代码怎么拆、函数怎么写、已完成进度、调查过程 |
| `README.md` | 当前依然成立的跨文件事实与坑（复写，不按时间追加） | 源码现有结构复述、调试流水账、被推翻的旧结论 |
| `handoffs/*.md` | 某次交接时的进展、试错历程、阻塞疑问与下一步 | — |

### `SPEC.md`：契约与边界
- 只定义做完后外部可见的行为与边界；大计划可用单行 checkbox（`- [ ] 子项` 或 `- [ ] [[feature:0012]] 描述`）。
- 开工后除非需求目标本身变了，否则不要把实现方案回填进 SPEC。`affects` 可等文件落地后再用 `sbec edit <ref> --link ...` 挂上。

### `README.md`：活的事实表（无 frontmatter）
- 每条写清：结论、适用条件、如何验证。
- **原地改写，绝不按日期往下堆砌**。推翻的假设直接删改；当前代码长什么样由代码和单文件文档负责，不在 README 里抄一遍。

### `handoffs/*.md`：唯一的时间线快照
- `sbec new handoff` 会新建当前 active 快照并自动将上一份标为 `superseded`。所有「试了什么、卡在哪、下一步谁接手做什么」都放这里。

### Feature 收尾（标 `done` 之前）
把 `README.md` 里的知识沉淀到长期入口，避免锁死在历史目录里：
- 落在具体源文件上的坑与约束 → 移入该文件文档的 `notes`
- 以后扩展某模块的步骤与不变量 → 写入或更新 `guide`
- 跨多文件且无单一归属的约束 → 留在 `README.md`

## guide（`.sbectrum/guides/NNNN-slug.md`）

当新建模块或改变模块的扩展方式时编写，`affects` 必填（可填目录覆盖其下所有文件）。不要让后来者靠「照猫画虎抄邻居文件」去猜隐形协议。

把 guide 当作给陌生实现者的操作手册，只写这三件事，不写设计感想或历史演进：

1. **接口边界**：调什么入口，哪些内部状态绝不能直接碰。
2. **怎么加一个新的 X**：最短分步路径，直接点名一个标准范例文件或给最小模板。
3. **不变量**：必须守住什么条件，破坏后会引发什么后果。
