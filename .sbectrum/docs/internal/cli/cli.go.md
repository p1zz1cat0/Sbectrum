<!-- sbectrum:overview -->

CLI 的 Kong 注册与程序入口。Main 以 0/1 返回命令结果，请求 help 时只输出帮助；对 `reportedError` 不重复打印，其余错误经 `sanitizeWorkspacePaths` 消除工作区绝对路径。IsCommand 识别顶层命令和别名，供桌面壳决定按 sbec 运行还是打开窗口。JSON 输出参数只挂到 ask、version 和 update。edit 的帮助说明元数据和 lifecycle 操作。

<!-- sbectrum:notes -->
