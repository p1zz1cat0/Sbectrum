<!-- sbectrum:overview -->

共享 CLI 的 `version` 与 `update` 不加载工作区。dry-run 展示版本与路径，实际更新需 TTY 确认或显式 `--yes`。提示到 stderr，结果到 stdout。两个命令都支持 --json。

<!-- sbectrum:notes -->

POSIX `test -t 0` 会区分 TTY 和同属字符设备的 `/dev/null`。
