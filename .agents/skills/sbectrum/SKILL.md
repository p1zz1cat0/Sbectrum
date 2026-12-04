---
name: sbectrum
description: '在含 .sbectrum/ 的仓库找代码、读改代码时使用。'
---

# Sbectrum

`.sbectrum/` 把手写上下文挂在源码路径上。`sbec` 在工作区内任意目录可用；若 PATH 上找不到或没有语义索引，告诉用户并退回常规工具，不要自行安装或跑 `index build`（会外发代码）。

动手前可跑 `sbec status` 看一眼整体状态，或用 `sbec list files --stale`、`sbec list features` 查看待复核文件与在途计划。

## 1. 定位源码（where）

不知道该看哪个文件时（用户只给现象、不知道代码里叫什么、或 grep 没命中／命中太多），用语义检索按行为找文件；已知标识符、文件名或报错原文时直接 grep：

```sh
sbec where "打开编辑窗口时光标自己跳进标题框"
sbec where "读取沙盒外文件" --path internal/core/ --top 3
sbec where "索引库内文件的实现" --fast
```

- 查询用一句话写清行为或现象；前几名往往都是合理入口，一起看一眼。
- `--fast` 跳过 judge 只算向量相似度，非必要不使用；`--path` 缩小范围（相对仓库根，支持文件、目录或加引号的 `**` glob，可重复传）。
- 报错提示无索引时退回 grep；stderr。

## 2. 读/改代码之前（query）

**先查文档，再读代码。** 读或改任何源文件前，必须先跑：

```sh
sbec query path/to/file.go ...
```

支持一次传多个目标，或通过 `-` / 管道按行传入。不要跳过 `query` 直接通读源码：

- **Sections**：给出源码职责块的行号范围。直接按行号只读与任务相关的段落，不要通读整个大文件；出现 `warning:` 说明源码里的 `sbec:section` 标记损坏，按提示修好。
- **guide**：模块的扩展契约（列了标题时用 `sbec query <编号>` 展开）。按 guide 扩展，不要照抄邻近代码；guide 与现状不符时直接指出。
- **affects**：改当前文件时必须一起检查的文件；带 `why` 的强关联通常要一起改。
- **stale**：标题带 ` · stale` 说明源码改过但文档未复核，内容可能过期。

## 3. 写文件文档与分区（反复述铁律）

改完源码后，同步更新 `.sbectrum/docs/<源文件路径>.md`（新建时无需手写 frontmatter，`confirm` 会补全）。正文固定由两行注释分成两段，顺序不可换：

```markdown
<!-- sbectrum:overview -->

这个文件在系统里的职责边界与核心机制。

<!-- sbectrum:notes -->

删掉就会让人踩坑的隐性约束，没有就留空。
```

**严禁机械复述代码与堆砌无用决策细节：**

- **Overview 写职责与机制，不写函数清单**：禁止逐个点名函数「`foo` 调用 `bar`，`baz` 解析参数」地把源码翻译成自然语言。读代码一眼能看到的签名、字段、分支流程一律不写；只写它在模块里的边界、关键数据流向和核心假设。
- **Notes 只放「删掉就会踩坑」的单文件隐性知识**：必须通过这条测试——*如果删掉这条笔记，后来的人是不是得靠调试、翻 git 历史或复盘事故才能重新发现？*（例如：两行顺序调换会死锁、看似等价的标准库写法在某边界下行为不同、外部工具的路径基准不一致）。常规实现摘要、改动流水账、「为什么没选方案 B」的自我辩护一律不放；没有就留空。
- **`affects` 只记强绑定**：只有两端必须同步改（如协议两端、解析器与对应生成器）才在 frontmatter 写 `affects`（可带 `why` 触发提交提醒），不要把普通 import 依赖塞进去：
  ```yaml
  affects:
    - path: internal/server/proto.go
      why: 修改帧格式时读写两端必须同步更新
  ```
- **`sbec:section` 只用于多职责大文件**：仅在数百行以上、含多个独立职责块的文件中用独占一行的注释划块（`//`、`/* ... */` 或 `#`），小文件或单一职责文件绝不添加。`BEGIN` / `END` 大写、标题严格配对、扁平不嵌套，同名块会自动合并行号；不要把行号手抄进文档：
  ```go
  // sbec:section BEGIN Render Pass
  ...
  // sbec:section END Render Pass
  ```

## 4. 确认与同步（confirm / sync）

写完或核实完文档后运行 `confirm`（支持传源码路径、文档路径、多个目标或管道）：

```sh
sbec confirm path/to/file.go
sbec confirm --changed              # 批量确认 git 工作区与暂存区里改过的文档
```

- 文档标了 `stale` 但核实后内容仍然准确，直接 `sbec confirm` 刷新即可，不必硬改文字。
- 只改元数据（`--title`、`--lifecycle`、`--status`、`--link`、`--unlink`）用 `sbec edit <target>...`；改了正文必须跑 `sbec confirm`。
- 源文件改名或删除后跑 `sbec sync` 迁移文档、清理空文档并归档孤儿。

## 相关技能与参考

| 场景 | 去看 |
|---|---|
| 开 feature、写 SPEC / README / handoff、写模块 guide | **sbectrum-records** |
| `.sbectrum/config.toml` 与语义索引管理命令 | [references/config.md](references/config.md) |
