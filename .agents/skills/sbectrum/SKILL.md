---
name: sbectrum
description: '在含 .sbectrum/ 的仓库找代码、读改代码时使用。'
---

# Sbectrum 的一套完整工作流

如果你要专门核对 stale 的文档！可以跑 `sbec list files --stale`

## 1. 定位源码（where）

用户只描述现象、不知道在哪、或 grep 没命中／命中太多，用自然语言按行为找文件。

```sh
sbec where "打开编辑窗口时光标自己跳进标题框"
sbec where "读取沙盒外文件" --path internal/core/ --top 3
sbec where "索引库内代码的实现" --fast
```

- 查询用一句话写清行为或现象；前几名往往都是合理入口，都 query 一下看看哪些是合理入口。
- `--fast` 跳过 judge 只算向量相似度，准确率堪忧，非必要不使用；
- `--path` 限定扫描范围（相对仓库根，支持文件、目录或加引号的 `**` glob，可重复传）。
- 报错提示无索引时退回 grep；stderr。

## 2. 读/改代码之前（query）

**这个文件是不是我要找的呢——** 读或改任何源文件前，先跑：

```sh
sbec query path/to/file.go ...
```

支持一次传多个目标，或通过 `-` / 管道按行传入。

- **Sections**：文件内这段在做什么。直接按行号只读与任务相关的段落，不要轻易通读整个大文件；出现 `warning:` 说明源码里的 `sbec:section` 标记损坏，请按提示修好。
- **guide**：模块的扩展教程。按 guide 扩展，不要照抄邻近代码。
- **affects**：改当前文件时必须一起检查的文件；带 `why` 的强关联通常要一起改。
- **stale**：标题带 ` · stale` 说明源码改过但文档未复核，内容可能过期。

## 3. 写文件文档

改完源码后，同步更新 `.sbectrum/docs/<源文件路径>.md`。新建时无需手写 frontmatter，`confirm` 会补全它。正文就是一段自由文本，即 overview，不再有 sentinel 分段：

```markdown
这个文件在模块里的角色，承担了什么，什么时候要看这个文件。
```

旧的 overview/notes sentinel 文档只有在用户级 config 写 `legacy_notes = true` 时才被 `confirm` 原样保留，否则报错；迁移时删掉两行 sentinel、只留 overview。

**严禁机械复述代码与堆砌无用决策细节：**

- **Overview 写职责和机制，不写函数清单**：禁止逐个点名函数地把源码翻译成自然语言。读代码一眼能看到的一律不写；Overview 做的只有一件事，如果一个新来的面对一堆文件名根本一个样的文件，能不能靠它筛选出对的那个。
- **`affects` 只记强绑定**：只有两端必须同步改（如协议两端、解析器与对应生成器）才在 frontmatter 写 `affects` 带上 `why` 就会在只改一端就提交的时候提醒你。
  ```yaml
  affects:
    - path: internal/server/proto.go
      why: 修改帧格式时读写两端必须同步更新
  ```
- **`sbec:section` 只用于多职责大文件**：仅在数百行以上、含多个独立职责块的文件中用独占一行的注释划块（`//`、`/* ... */` 或 `#`），小文件或单一职责文件绝不添加。`BEGIN` / `END` 大写、标题会严格配对、不可以嵌套：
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
- 源文件改名或删除后跑 `sbec sync` 迁移文档、清理空文档并删除孤儿文档（git 能找回的才删），这些文档改动会自动暂存。

## 相关技能与参考

| 场景 | 去看 |
|---|---|
| 开 feature、写 SPEC / README / handoff、写模块 guide | **sbectrum-records** |
| `.sbectrum/config.toml` 与语义索引管理命令 | [references/config.md](references/config.md) |
