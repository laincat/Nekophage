# Nekophage

English | [简体中文](README.md)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/nekophage-logo-dark.png">
  <img src="docs/assets/brand/nekophage-logo.png" alt="Nekophage" width="720">
</picture>

The desktop companion to Nekularity reads comics and novels and plays videos from Venera-compatible sources. It uses Go and MyGo and is licensed under LGPL-3.0-or-later with the App Store / DRM Exception. [MyGo](https://github.com/egoist/mygo)

Logic comes from [VeneraCat Core](https://github.com/laincat/VeneraCat-Core), compiled into the same executable: no FFI, no cgo, no separate Core process.

## Quick start

With Go 1.27 or later, run the following from the repository root (use Git Bash on Windows).

```sh
scripts/fetch-core.sh
go run .
```

## Distribution

Windows ships a portable build only: download `Nekophage-<version>-windows-amd64-<commit>.7z` and extract it with 7z somewhere writable (for example `D:\Apps\Nekophage`). The `data`, `cache`, `logs` and `webview` folders sit beside the executable; there is no setup program, no install or uninstall step and no registry entry. The build is unsigned, so Windows stops it once on first start — allow it with More info → Run anyway. The file hash is in the matching `.sha256`.

## Documentation

- [Desktop features](docs/FEATURES.en.md)
- [Building and packaging](docs/DEVELOPMENT.en.md)
- [Verification status](docs/STATUS.en.md)

## Dependency maintenance

Dependabot checks the Go modules and Actions weekly, groups patch/minor into one PR per ecosystem, leaves a major version as a decision of its own, and **merges nothing by itself**; configuration is `.github/dependabot.yml`.

## Licence

LGPL-3.0-or-later with the App Store / DRM Exception; see [LICENSE](LICENSE). The GPL-3.0 text it incorporates is in [COPYING](COPYING).
