# 内置播放器资源

[English](NOTICE.en.md) | 简体中文

`hls.min.js` 是未经修改的 HLS.js `1.7.6-0.canary.12168`，对应上游提交
`11ebb651a603b1b1c8c6ea27eb55ea2ca6d86564`。运行 `npm pack hls.js@1.7.6-0.canary.12168 --ignore-scripts`，
提取 `package/dist/hls.min.js`（626820 字节，SHA-256
`fa06d3e2a29859a25e2f9131f1cb88578c1b475d510c289819d47c9d50e4c0f3`）。

- HLS.js © 2017 Dailymotion 及其贡献者,Apache License 2.0,上游版权说明见同目录
  `HLS-LICENSE.txt`,Apache-2.0 完整条款见 `APACHE-2.0.txt`。
- 采用内置而不是运行时从 CDN 拉取,这样播放器离线可用,远端脚本也无法改变页面
  执行的内容。升级时需同时更新文件、此说明与 SHA-256。

`player.html` 是本仓库自己的页面,授权与其他部分一致。
