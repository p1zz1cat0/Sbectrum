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

## 打包

运行以下命令可生成 macOS 和 Linux 的 arm64、x64 压缩包。每个 `.tar.gz` 使用 gzip 级别 9，并附有独立的 SHA-256 校验文件。

```sh
Scripts/packaging/package-release.sh --gh-assets v1.2.3
cd .build/gh-assets/v1.2.3
shasum -a 256 -c *.sha256
```

- [MIT 许可证](LICENSE)与[第三方声明](THIRD_PARTY_NOTICES.md)
