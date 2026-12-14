---
title: "global_env"
overview_updated: "2026-12-03"
source_hash: "git:4e5b99ed2bfe0845da6ef9b8a7e392e76aac6181"
created: "2026-10-07"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

全局 dotenv 的秘密边界。lookupKey 优先非空进程环境，缺失才读全局 .env；不读旧仓库 secrets、不把 dotenv 注入进程环境。读时要求真实目录、regular .env 与精确 0600 权限。parseEnv 仅解析单行赋值、可选 export、单双引号与注释，不执行 shell、不展开变量，重复键／错误格式拒绝，错误只带行号不回显值。SetKey 根据当前服务 key_env 接受单行有界 key，空输入删除目标，保留其他行，稳定 .env.lock 上的 flock 串行化完整 read-modify-write，原子文件写入 0600；锁拒绝 symlink。输出只含 Env／Source 元数据，环境变量可继续覆盖文件。明文文件不防御同用户恶意程序。

<!-- sbectrum:notes -->
