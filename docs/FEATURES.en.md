# Desktop features

English | [简体中文](FEATURES.md)

## Shape

- **Main window**: native UI, written in Go, drawn by MyGo on the GPU, with no WebView: it opens at once and takes little memory. The reader, verification and player windows use WebViews.
- **Reader**: a web page in a WebView. Go fetches each page through the source's own rules and streams it, so a source that needs a Referer or a login still shows its pages.
- **Verification**: a Cloudflare challenge opens in a window of its own and the app continues once it is passed.
- **Search every source**: one keyword searches all installed sources, results are merged with their source on each card, and opening another source's comic switches to it.
- **Source management** installs comic sources, novel sources, video sources and Kazumi rules from a URL or local file. Unified collections subscribe to `source.json` and verify artifact size and SHA-256 before installation. Kind, script and enabled state persist across restarts.
- **Novels** has a popular catalogue, search, details and a chapter list. Chapters render as plain text. The shelf keeps bookmarks and the most recently read chapter and page, and the reader provides a static comic adaptation entry (storyboard generation/checkpoint resume, cross-chapter character sheets, panel/chapter rendering and budget caps).
- **Video**: choose a provider, search, select a line/episode and play. The local media proxy retains source headers and cookies; the player uses native MP4 or HLS.js and persists resume positions. Windows fixtures verify actual pixels, Range, authentication and resume; this does not establish live sites, DRM, subtitles or PiP.
- **Source settings**: a source's `settings` declaration becomes selects, switches and inputs — MangaDex's image quality, Copy Manga's CDN line.
- **Search filters**: the filters a source offers — sorting, content rating, status and the rest — instead of quietly searching with the defaults.
- **Search history**: remembers recent keywords and offers them on the empty results screen; an official backup's search history comes along too.
- **Kept pages**: keep the page you are reading with one click, see them as thumbnails on the shelf, and jump back to that chapter.
- **Shelf**: reading history and favourites; where you stopped is kept with the page and a percentage. Opening a chapter remembers where you are, the details screen keeps a comic in the folder you pick, and 继续 goes straight back to that chapter; folders can be created, renamed and deleted, and comics moved between them.
- **Backup import**: reads an official `.venera` backup, previews it, then imports what is supported — source scripts, installed through the normal flow so nothing from the backup runs unchecked, and their data, kept exactly as written.
- **Local Magpie**: connection, model discovery, streaming through three standard protocols and a cancellation entry are implemented, with evidence against the installed gateway on Windows. Magpie continues to own accounts, provider plugins and routing; the desktop client does not duplicate them. macOS and other environments require their own verification. See [docs/MAGPIE-DESKTOP.en.md](MAGPIE-DESKTOP.en.md).
- **Workbench**: a later module, modelled on Magpie's built-in module switches; see [docs/ARCHITECTURE.en.md](ARCHITECTURE.en.md).

## Status

The reading path (add a source → search → details → read) has real-source and offline-fixture evidence on Windows. The current tree has rerun native details, actual reader decoding and persisted shelf progress; request cancellation and image budgets have race tests. Evidence remains specific to its commit and platform: Windows success does not validate current macOS/Linux behavior. Local MP4/HLS, installation through normal source management and restoration after restart have Windows execution evidence. Real Core/HTTP race cases verify video replacement/closure cancellation, retained pagination queries and rejection of late results; the studio comes later. See [docs/STATUS.en.md](STATUS.en.md).
