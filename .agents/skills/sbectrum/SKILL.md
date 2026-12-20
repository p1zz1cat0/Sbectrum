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

改完源码后，检查 `.sbectrum/docs/<源文件路径>.md` 的正文还对不对。文件文档默认是纯 Markdown；仅有 `affects` 时才写 frontmatter。标题和 active lifecycle 由源码路径及文档位置推导。

正文是 **read-when**：一个列表，列出需要读这个文件的理由。别的 agent 只看文件名和这个列表，决定要不要把文件读进上下文；决定要读，它会自己读代码。

```markdown
- <需要阅读这个文件的任务或问题>
- <另一个独立的触发条件>
```

- 每项描述一个独立的阅读理由
- 从调用者、开发者或排障者的视角描述
- 使用具体的行为、现象或修改目标
- 只保留有助于区分相邻文件的信息
- 实现变化但触发条件不变时直接 confirm

**其他文档规则：**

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

- 文档标了 `stale` 但核实后内容仍然准确，直接 `sbec confirm` 刷新本地 `.sbectrum/confirmed` 即可。这个文件不进 Git，可复制到另一台机器；缺少确认记录时视为 stale。
- 文件文档退役用 `sbec edit <target> --lifecycle superseded` 或 `archived`；正文字段和 affects 直接编辑 Markdown，再运行 `confirm`。feature/guide 等记录的属性走 `sbec edit`。
- 源文件改名或删除后跑 `sbec sync` 迁移文档、清理空文档并删除孤儿文档（git 能找回的才删），这些移动和删除会自动暂存。旧版 frontmatter 的一次性转换独立于 `sync` 与 `confirm`。转换后先单独提交文档，再恢复 `confirm --changed` 工作流。

## 相关技能与参考

| 场景 | 去看 |
|---|---|
| 开 feature、写 SPEC / README / handoff、写模块 guide | **sbectrum-records** |
| `.sbectrum/config.toml` 与语义索引管理命令 | [references/config.md](references/config.md) |
