# Building and packaging

English | [简体中文](DEVELOPMENT.md)

## Building

Needs Go 1.27 or later. On Windows, run these build commands in Git Bash; packaging first verifies the selected Core checkout against the generated version stamp and rejects a dirty checkout or a stale stamp.

```sh
scripts/fetch-core.sh      # fetches Core's upstream main into build/core
go build -o build/Nekophage.exe .  # Windows; keep the output under build/
./build/Nekophage.exe -version     # version, Core commit, source API level, own commit and Go runtime, no window
go test ./...                     # unit and end-to-end tests
python scripts/package-windows.py # Windows + Python 3.11+: build and verify the portable 7z package
```

On macOS, build the native program with `go build -o build/Nekophage .`. Windows ships a portable build only — there is no setup program: one command writes the 7z under `build/releases/` containing the executable, license, bilingual instructions, build information and SHA-256 checksums. It actually extracts the archive, verifies every file hash and the file list, and runs the extracted executable with `-version`. The output is only the `.7z` and its `.7z.sha256`; no zip and no setup.exe are produced, and nothing is installed, written to the registry, altered in user data or published remotely. The archive is extracted where it is run, with `data`, `cache`, `logs` and `webview` beside the executable.

`go.mod` replaces Core with `build/core`; once Core has release tags it becomes a plain dependency. Linux needs GTK 3 (`libgtk-3-0`) and, for web pages, WebKitGTK 4.1 (`libwebkit2gtk-4.1-0`); Windows needs the WebView2 runtime (Windows 11 has it).

### Real macOS run evidence

The `macos-run` job in `.github/workflows/ci.yml` runs `sh scripts/macos-run.sh` on `macos-26`. It builds and ad-hoc signs `Nekophage.app` from this checkout with `scripts/package-macos.sh`, starts the real process and waits for `nekophage: Core ... ready`, opens the reader in a real WKWebView against loopback pages (requiring `decoded>0`), measures the cold and prewarmed reader with `scripts/reader-timing.sh`, and finally runs `go run ./cmd/runcheck` for the headless Core image pipeline (including a source's `modifyImage` rotation), the local half of resume, and writing/reopening `settings.json` and `shelf.json`.

"Real" here means measured in a process on this machine: it is not a unit test, and it does not prove signing identity, display, sound or a physical Mac's desktop session. `go test ./...` still only says the tests pass. The evidence lands in `build/macos-run`; `SUMMARY.txt` and each `*.log` name the layer a fact came from.

To measure it yourself:

```sh
sh scripts/reader-timing.sh   # cold and prewarmed reader, comparable on one machine
sh scripts/macos-run.sh       # the whole macOS evidence chain, macOS only
```

## Post-release readback

Replacing an asset under the same name does not mean the new bytes are being served: `https://github.com/<owner>/<repo>/releases/download/<tag>/<file>` can keep returning the cached copy for a while. This was seen for real — the API reported the new asset digest while the same plain URL still handed back the previous package, and only a URL with a random query returned the new one. What to do: download from the plain URL first and compare the **sha256 of the bytes you actually got** with the API's `assets[].digest`; if they differ the edge cache has not caught up, so fetch again from a URL with a random query and compare once more; only then compare against the published `.sha256`. The API digest is the authority, not the fact that a download finished:

```sh
set -eu
tag=v0.3.1
asset=Nekophage-0.3.1-windows-amd64-3d359ae.7z
endpoint="repos/laincat/Nekophage/releases/tags/$tag"
url="https://github.com/laincat/Nekophage/releases/download/$tag"
work=$(mktemp -d)
cd "$work"
expected=$(gh api "$endpoint" --jq ".assets[] | select(.name == \"$asset\") | .digest")
case "$expected" in sha256:*) ;; *) exit 1 ;; esac
curl -fL "$url/$asset" -o "$asset"
if ! printf '%s  %s\n' "${expected#sha256:}" "$asset" | sha256sum -c -; then
  curl -fL "$url/$asset?v=$(date +%s)" -o "$asset"
  printf '%s  %s\n' "${expected#sha256:}" "$asset" | sha256sum -c -
fi
curl -fL "$url/$asset.sha256" -o "$asset.sha256"
sha256sum -c "$asset.sha256"
```

Rule: the downloaded sha256 must first equal the API's `assets[].digest` (if not, re-fetch with a random query), and then equal the published `.sha256`; only then has the readback passed. When just two of the three agree, find out whether the old package was served instead of calling it live.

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
| `cmd/*` | verification tools: window screenshots (`uicheck`), the reader (`readercheck`), sources and verification (`verifycheck`), backup import (`importcheck`), windowless run evidence (`runcheck`) |
| `scripts/live-sources.sh` | one command that runs the live end-to-end test for every source script in a directory |

How the real-source and manual checks are run is in [docs/STATUS.en.md](STATUS.en.md); `go run ./cmd/verifycheck --help` lists its flags.
