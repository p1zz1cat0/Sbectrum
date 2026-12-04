# Sbectrum

Sbectrum 把手写文档挂到源码路径上。Go CLI `sbec` 可以按文件查询说明、检查文档是否过期，并维护项目计划和模块指南。

## 安装与使用

在 macOS 或 Linux 上安装，按脚本提示把安装目录加入 `PATH`。之后可以运行 `sbec update` 升级。

```sh
curl -fsSL https://sbectrum.com/install.sh | sh
```

也可以用 Go 1.25 或更高版本从源码构建。

```sh
go build -o .build/sbec ./cmd/sbec
.build/sbec --help
```

在要记录文档的项目中运行 `sbec init`。写好文件文档后，用 `sbec confirm <文件路径>` 校验并记录源码版本，用 `sbec query <文件路径>` 阅读对应说明。

- [MIT 许可证](LICENSE)与[第三方声明](THIRD_PARTY_NOTICES.md)
