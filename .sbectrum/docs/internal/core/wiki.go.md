---
title: "wiki"
overview_updated: "2026-11-03"
source_hash: "git:0a020d29bb93d97b371227a81bb513ed3ba9256b"
created: "2026-10-14"
lifecycle: active
old: true
---

<!-- sbectrum:overview -->

Wiki 打开给定文件并通过 io.Copy 原样输出，保持 frontmatter、CRLF 与缺少结尾换行的文件字节。仅处理文件与写入错误，不查找工作区，不解析、不登记、不搜索。ArchiveWikiPage 另存一份带日期的页面副本到全局配置目录下的 wiki/，文件名用页面首个一级标题、没有时用源文件名、最长 60 字，副本开头用 HTML 注释记下源文件绝对路径。文件已在归档目录内时直接返回该路径，不重复嵌套。同名同日同内容复用，内容变化加 -2 起的数字后缀，旧页面不删除。归档在 stdout 之后执行，失败只警告，退出码不变。

<!-- sbectrum:notes -->

- 归档目录来自 `ensureGlobalConfigDir()`，受 `SBECTRUM_HOME` 控制，权限 0700，页面 0600；不用 `os.UserCacheDir()`，因为页面是给人回看的，不是可丢的临时缓存。
- 页面名是 `<本地日期>-<slug>.md`；slug 来自标题，保留任意文字的字母与数字，其他字符折成单个短横线，所以中文标题不会退化成 `page`。
- 标题只认一级 ATX 标题；代码围栏内的 `#` 行不是标题，`##` 也不是，取不到就用源文件名。文件名多半是 `PLAN.md` 这类通用词，标题才分得清。
- 归档不参与 registry、`sync`、`health` 与语义索引；`ls` 归档目录就是时间线。
- 时间戳只在归档名里，不写进页面正文。
