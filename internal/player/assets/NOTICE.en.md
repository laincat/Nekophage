# Bundled player assets

[简体中文](NOTICE.md) | English

`hls.min.js` is the unmodified HLS.js `1.7.6-0.canary.12168` build from commit
`11ebb651a603b1b1c8c6ea27eb55ea2ca6d86564`. Run `npm pack hls.js@1.7.6-0.canary.12168 --ignore-scripts`
and extract `package/dist/hls.min.js` (626820 bytes, SHA-256
`fa06d3e2a29859a25e2f9131f1cb88578c1b475d510c289819d47c9d50e4c0f3`).

- HLS.js © 2017 Dailymotion and contributors, Apache License 2.0 — the upstream copyright notice
  is in `HLS-LICENSE.txt`, and the complete license terms are in `APACHE-2.0.txt`.
- It is bundled rather than fetched at run time so the player works offline and
  a remote script cannot change what the page executes. Do not replace it with
  a CDN import; update this note, the file and the hash together.

`player.html` is this repository's own page, licensed like the rest of it.
