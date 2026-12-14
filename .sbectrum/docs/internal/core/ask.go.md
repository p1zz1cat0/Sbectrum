---
title: "ask"
overview_updated: "2026-10-14"
source_hash: "git:eb9d59663c5296ee24b41295aefaf2abc80f7dc7"
created: "2026-10-13"
lifecycle: "active"
old: true
---

<!-- sbectrum:overview -->

`sbec ask` 的一次性问答。ReadAskRequest 严格读取一个问题 JSON 对象（可选 markdown），拒绝未知字段、尾随内容、空问题、重复 id 与没有 label 的选项；AskOption 可以输入字符串或 {label, detail}，页面一律收到对象。ReadAskInput 读取管道，首个非空白字节为 { 时沿用 JSON 解析，否则作为原样 Markdown 背景并创建 id 为 answer 的自由回答题；空输入或读取错误失败。ServeAsk 用共用渲染器生成 contextHTML，提供 ask.html、markdown.css 与 /api/questions；/api/answers 要求每题按顺序作答，choice 是合法选项或有非空 message。合法提交返回结果并退出，不合法回 400 继续等待，不写文件。

<!-- sbectrum:notes -->

字段名沿用 bug 线程的 question / answer（MessageText），两边的 agent 只学一套写法。
