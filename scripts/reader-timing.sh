#!/bin/sh
# Measures the two numbers behind the prewarmed reader, on a real desktop:
# the cold open (WebView startup + chapter + first page) and the prewarmed open
# (chapter + first page, with the WebView started earlier).
#
#   sh scripts/reader-timing.sh
#
# The same mechanism the app uses: app.go starts the reader's WebView while the
# shelf is on screen, so a resume click only pays the chapter load. This script
# opens the reader twice against the repository's loopback pages: once cold and
# once after a simulated shelf pause. It asserts that both runs decoded a page;
# the times are reported, not asserted, because CI machines vary.
#
# These are this machine's numbers. The 632 -> 159 ms figure quoted in project
# reports came from a Windows full-open measurement and is not reproduced here.
set -eu

cd "$(dirname "$0")/.."

out=build/probes
mkdir -p "$out"
bin=$out/readercheck
src=internal/reader/testdata/loopback_source.js

if [ ! -f "$src" ]; then
	printf 'reader-timing: missing %s\n' "$src" >&2
	exit 2
fi

go build -o "$bin" ./cmd/readercheck

run_once() {
	name=$1
	shift
	log=$out/reader-timing-$name.log
	if ! "$bin" -script "$src" -query probe -serve 18731 -timing -out "$out/timing-$name.png" "$@" >"$log" 2>&1; then
		cat "$log" >&2
		printf 'reader-timing: %s run failed\n' "$name" >&2
		exit 1
	fi
	if ! grep -q 'timing: load-to-first-image=' "$log"; then
		cat "$log" >&2
		printf 'reader-timing: %s run printed no timing line\n' "$name" >&2
		exit 1
	fi
	if ! grep -q 'decoded=[1-9]' "$log"; then
		cat "$log" >&2
		printf 'reader-timing: %s run decoded no page\n' "$name" >&2
		exit 1
	fi
}

run_once cold
run_once warm -prewarm -prewarm-wait 3s

cold_create=$(sed -n 's/.*timing: webview-create=\([0-9]*\)ms.*/\1/p' "$out/reader-timing-cold.log" | tail -1)
cold_load=$(sed -n 's/.*timing: load-to-first-image=\([0-9]*\)ms.*/\1/p' "$out/reader-timing-cold.log" | tail -1)
warm_create=$(sed -n 's/.*timing: webview-create=\([0-9]*\)ms.*/\1/p' "$out/reader-timing-warm.log" | tail -1)
warm_load=$(sed -n 's/.*timing: load-to-first-image=\([0-9]*\)ms.*/\1/p' "$out/reader-timing-warm.log" | tail -1)

printf 'reader-timing: webview-create cold=%sms warm=%sms\n' "$cold_create" "$warm_create"
printf 'reader-timing: load-to-first-image cold=%sms prewarmed=%sms (the wait the resume click skips)\n' "$cold_load" "$warm_load"
printf 'reader-timing: logs %s/reader-timing-{cold,warm}.log\n' "$out"
