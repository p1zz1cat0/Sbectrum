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

- 支持 `--body` 从 stdin 写入初始正文并自动完成校验确认。
- 正文中提到其他条目状态时用 `[[feature:0009]]`（歧义时写 `guides/0001-x.md`）。过时条目用 `sbec edit <ref> --lifecycle superseded`（或 `archived`）退役，它会立刻移出仓库到 `~/.sbectrum/archive/`；feature 标 `done` 时它的 handoff 也会移走。查归档用 `sbec find <词> --all`。

## feature（`.sbectrum/features/NNNN-slug/`）

三类文件职责真的不同！不要串味：

| 文件 | 只写什么 | 严禁写什么 |
|---|---|---|
| `SPEC.md` | 目标、验收完成标准 | 代码怎么拆、函数怎么写、已完成进度、调查过程 |
| `README.md` | 协作看板，记录代码内部的关键信息与疑点、坑点 | 源码现有结构复述、调试流水账、被推翻的旧结论 |
| `handoffs/*.md` | 收工——你要汇报或委托什么 | — |

### `SPEC.md`

你对这次任务充满信心，并做好了 SPEC 要交给多人协作的准备。
在建立 feature 的之前，请在内部完成以下分析：
1. 识别该领域顶尖专业人士会采取，但我没有明确要求的必要工作。
2. 确定适用于当前目标的具体专业方法，工具，和执行路径。
3. 建立我与你以外的客观验收机制。
4. 结合上面三点，将最初的原始需求重写为一篇真正的技术文档。
对于那些无法通过客观证据消除，或偏好或价值取舍的分歧，再次讨论后再说。

### `README.md`
- 这真的只是一个 Kanban，可以往上写任何这个 feature 任务内有实际价值的事情。
- **原地改写，绝不按日期往下堆砌**。推翻的假设直接删改。

### `handoffs/*.md`
- 这也只是一个普通的 handoff 文档。
- `sbec new handoff` 会新建当前 active 快照，并把上一份标为 `superseded` 移出仓库。

### Feature 收尾（标 `done` 之前）
把 `README.md` 里的知识沉淀到长期入口，避免锁死在历史目录里：
- 落在具体源文件上的坑与约束 → 写成源码里紧挨代码的普通注释，落不到具体行就写文件头
- 以后扩展某模块的步骤与不变量 → 写入或更新 `guide`

## guide（`.sbectrum/guides/NNNN-slug.md`）

当新建模块或改变模块的扩展方式时编写，`affects` 必填（可填目录覆盖其下所有文件）。不要让后来者靠「照猫画虎抄邻居文件」去猜隐形协议。

把 guide 当作给陌生实现者的操作手册，只写这三件事，不写设计感想或历史演进：

1. **接口边界**：调什么入口，哪些内部状态绝不能直接碰。
2. **怎么加一个新的 X**：最短分步路径，直接点名一个标准范例文件或给最小模板。
3. **不变量**：必须守住什么条件，破坏后会引发什么后果。
