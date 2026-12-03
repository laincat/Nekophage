# Building and packaging

English | [简体中文](DEVELOPMENT.md)

## Building

Needs Go 1.27 or later. On Windows, run these build commands in Git Bash; packaging first verifies the selected Core checkout against the generated version stamp and rejects a dirty checkout or a stale stamp.

```sh
scripts/fetch-core.sh      # fetches Core's upstream main into build/core
go build -o build/Nekophage.exe .  # Windows; keep the output under build/
./build/Nekophage.exe -version     # version, Core commit, source API level, own commit and Go runtime, no window
go test ./...                     # unit and end-to-end tests
python scripts/package-windows.py # Windows + Python 3.11+: build and verify a portable ZIP
python scripts/package-windows.py --nsis <makensis.exe>  # same, plus a per-user setup.exe
```

On macOS, build the native program with `go build -o build/Nekophage .`. The Windows packaging script writes a ZIP under `build/releases/` containing the executable, license, bilingual instructions, build information and SHA-256 checksums. It actually extracts the archive, verifies all file hashes and runs the extracted executable with `-version`. It does not install the app, alter user data or publish remotely. With `--nsis <makensis>` it also builds setup.exe, which installs under `%LOCALAPPDATA%\Programs\Nekophage` and writes a current-user uninstall entry and Start menu shortcut; uninstall keeps the `%APPDATA%\Nekophage` profile, and `/NOREGISTER` exists for isolated checks.

`go.mod` replaces Core with `build/core`; once Core has release tags it becomes a plain dependency. Linux needs GTK 3 (`libgtk-3-0`) and, for web pages, WebKitGTK 4.1 (`libwebkit2gtk-4.1-0`); Windows needs the WebView2 runtime (Windows 11 has it).

## Layout

| Directory | Contents |
|---|---|
| `internal/core` | Configures the desktop app’s shared Go host from Core `gohost` (including Wave 4B static comic adaptation) |
| `internal/adapt` | Novel-to-static-comic adaptation state machine, multi-chunk checkpoints, storyboards, character sheets and local panel storage |
| `internal/cookies` | Cookie jars isolated per source |
| `internal/store` | Source data, settings and plugin records on disk |
| `internal/library` | Installs, updates and removes sources; reads indexes |
| `internal/archive` | reads official `.venera` backups and turns them into a local import plan |
| `internal/reader` | The reader page and the image service |
| `internal/player` | Player page, local media proxy and session lifetime |
| `internal/browser` | The verification window |
| `internal/ui` | The main window: sources, search, details, the reader window |
| `cmd/*` | verification tools: window screenshots (`uicheck`), the reader (`readercheck`), sources and verification (`verifycheck`), backup import (`importcheck`) |
| `scripts/live-sources.sh` | one command that runs the live end-to-end test for every source script in a directory |

How the real-source and manual checks are run is in [docs/STATUS.en.md](STATUS.en.md); `go run ./cmd/verifycheck --help` lists its flags.
