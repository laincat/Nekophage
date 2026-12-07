#!/bin/sh
# macOS run evidence for CI, in one command.
#
#   sh scripts/macos-run.sh
#
# It builds the real application bundle from this checkout, starts the real
# binary, launches the real window, and runs the reader in a real WKWebView
# against loopback pages. The headless checks that follow use the same packages
# and the real Core runtime, so a green run says more than "the unit tests
# passed on macOS".
#
# Layer by layer, so a report cannot mix them up:
#   real app binary  package-macos.sh builds Nekophage.app and prints -version.
#   real launch      the bundle's own executable runs with a data directory; its
#                    "Core ... ready" line is read back from the process log, and
#                    the process must still be alive after the window is up.
#   real window      reader-probe.sh opens the reader in a WebView and requires
#                    the page to report decoded pages.
#   real timing      reader-timing.sh measures WebView creation and the
#                    chapter-to-first-image wait, cold and prewarmed.
#   real headless    runcheck uses the app's packages, real loopback HTTP, real
#                    Core image transforms and real settings/shelf files.
# What is NOT here: unit tests (go test ./... in scripts/check.sh), and any
# claim about a physical Mac's display, sound or signing identity.
set -eu

cd "$(dirname "$0")/.."

if [ "$(uname -s)" != "Darwin" ]; then
	printf 'macos-run: this collects macOS evidence and runs on macOS only\n' >&2
	exit 2
fi

out=build/macos-run
rm -rf "$out"
mkdir -p "$out"

say() { printf '== %s\n' "$*"; }

say "host"
{
	uname -a
	sw_vers
	go version
} | tee "$out/host.txt"

say "linked Core"
sh scripts/check-core.sh | tee "$out/core.txt"

say "build the app bundle from this checkout"
sh scripts/package-macos.sh | tee "$out/package.log"
app=build/macos/Nekophage.app/Contents/MacOS/Nekophage
if [ ! -x "$app" ]; then
	printf 'macos-run: package-macos.sh produced no executable at %s\n' "$app" >&2
	exit 1
fi
"$app" -version | tee "$out/version.txt"

say "start the real binary without a window"
# The collection command goes through the same path setup as the app and exits
# on its own, so its exit code is evidence that the built binary runs here.
"$app" -collection list -data-dir "$out/collection-data" >"$out/collection.json" 2>"$out/collection.log"
test -d "$out/collection-data"
cat "$out/collection.json"

say "launch the real app and wait for Core"
# A windowed process on a CI runner is the part that may not be drivable. The
# script fails rather than skipping: if this machine cannot start the window,
# the job's log says so with the app's own reason instead of a silent pass.
"$app" -data-dir "$out/app-data" >"$out/app.log" 2>&1 &
pid=$!
ready=0
for _ in $(seq 1 60); do
	if grep -q 'nekophage: Core .* ready' "$out/app.log" 2>/dev/null; then
		ready=1
		break
	fi
	if ! kill -0 "$pid" 2>/dev/null; then
		break
	fi
	sleep 0.5
done
if [ "$ready" -ne 1 ]; then
	cat "$out/app.log" >&2
	printf 'macos-run: the app process did not report its Core as ready\n' >&2
	kill "$pid" 2>/dev/null || true
	wait "$pid" 2>/dev/null || true
	exit 1
fi
# The readiness line is printed before the window loop starts. Staying alive a
# moment longer is what distinguishes an open window from a failing App.Run.
sleep 2
if ! kill -0 "$pid" 2>/dev/null; then
	cat "$out/app.log" >&2
	printf 'macos-run: the app exited after opening Core; the window did not stay up\n' >&2
	wait "$pid" 2>/dev/null || true
	exit 1
fi
grep 'nekophage: Core .* ready' "$out/app.log" | tail -1
# A screenshot is a bonus: capturing the screen can be denied to a CI session
# even when the window exists, and that denial is not a failure of the app.
if command -v screencapture >/dev/null 2>&1; then
	screencapture -x "$out/launch.png" 2>"$out/screencapture.log" || true
fi
kill "$pid" 2>/dev/null || true
wait "$pid" 2>/dev/null || true
printf 'macos-run: the app process started, opened Core and stayed up until stopped\n' | tee "$out/launch.txt"

say "real reader window against loopback pages"
sh scripts/reader-probe.sh | tee "$out/reader-probe.txt"
mkdir -p "$out/probes"
cp build/probes/reader.log build/probes/reader.png "$out/probes/"

say "reader timing, cold and prewarmed"
sh scripts/reader-timing.sh | tee "$out/reader-timing.txt"
cp build/probes/reader-timing-cold.log build/probes/reader-timing-warm.log "$out/probes/"
cp build/probes/timing-cold.png build/probes/timing-warm.png "$out/probes/"

say "headless Core paths, resume and profile storage"
rm -rf "$out/runcheck-data"
go run ./cmd/runcheck -data-dir "$out/runcheck-data" | tee "$out/runcheck.txt"
test -s "$out/runcheck-data/settings.json"
test -s "$out/runcheck-data/shelf.json"

say "summary"
{
	printf 'host: %s\n' "$(uname -srm)"
	printf 'app: %s\n' "$(head -1 "$out/version.txt")"
	printf 'real process: app binary start, window launch (app.log), WebView reader (probes/reader.log)\n'
	printf 'real measurements: reader-timing.txt, runcheck.txt (macOS timings are this run only)\n'
	printf 'not claimed here: unit tests, signing identity, physical display/audio\n'
} | tee "$out/SUMMARY.txt"

printf 'macos-run: PASS (evidence in %s)\n' "$out"
