---
title: "web"
overview_updated: "2026-10-14"
source_hash: "git:dd2341dd57219b884990711efbc18a56c8228ef7"
created: "2026-10-13"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

ask 与 diagram 共用的短命网页服务。`web/*.html` 与 `web/*.css` 内嵌进二进制，writePage 按名返回 HTML，共用 Markdown 样式由 markdown.go 提供。listenWeb 统一监听全部 IPv4 接口（0.0.0.0），localWebURL 给出实际端口的本机 URL，LANURLs 枚举启用接口的私有 IPv4 地址、排序去重并保持端口与路径。serveUntil 在随机端口上服务，URL 带 16 字节随机路径前缀，把可访问的地址交给 ready，done 关闭后 Shutdown；oneShot 给出只关一次的 done，重复提交不会 panic。

<!-- sbectrum:notes -->

路径前缀是防跨站 POST 的唯一手段：浏览器里的其他网页猜不到它，就写不进 `.sbectrum`。不要把 handler 挂到前缀之外。

Shutdown 最多等 1 秒，超时就 Close：浏览器会预开从不发请求的连接，Shutdown 对这种连接要等满 5 秒。触发 done 的那个请求已在 handler 返回时写完响应，Close 不会截断它。
