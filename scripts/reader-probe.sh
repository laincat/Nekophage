#!/bin/sh
# Checks that the reader decodes pages from a two-page loopback fixture by default.
#
#   NK_READ_SRC=/path/to/manhuagui.js NK_READ_QUERY=海贼王 sh scripts/reader-probe.sh
#
# Set NK_READ_SRC to try an external source instead. In either case, byte
# counts alone are not enough: the reader must decode an image.
#
# A site that refuses the request is not a defect here: the tool's own message is
# passed through so the reason stays attributable.
set -eu

cd "$(dirname "$0")/.."
layout=0
if [ "${1:-}" = --layout ]; then
	layout=1
	shift
fi
# Without NK_READ_SRC the repository own two-page loopback source is used, with
# readercheck serving the pages: the decode check then needs no site and no
# fixture from another repository.
src=${NK_READ_SRC:-internal/reader/testdata/loopback_source.js}
if [ ! -f "$src" ]; then
	printf 'reader-probe: no source script at %s (set NK_READ_SRC)\n' "$src" >&2
	exit 2
fi
query=${NK_READ_QUERY:-}
if [ -z "$query" ]; then
	if [ -n "${NK_READ_SRC:-}" ]; then query=海贼王; else query=probe; fi
fi
if [ -z "${NK_READ_SERVE:-}" ] && [ -z "${NK_READ_SRC:-}" ]; then
	NK_READ_SERVE=18731
fi

out=build/probes
mkdir -p "$out"
log=$out/reader.log
shot=$out/reader.png
if [ "$layout" = 1 ]; then
	src=internal/reader/testdata/loopback_source.js
	query=probe
	NK_READ_SERVE=18731
	log=$out/layout.log
	shot=$out/layout.png
	set -- -layout "$@"
fi

# NK_READ_SERVE=18731 serves one PNG on loopback, for a source whose chapter points
# at 127.0.0.1 — the same trick the iOS interface tests use. That makes the decode
# check runnable with no site at all.
serve=""
if [ -n "${NK_READ_SERVE:-}" ]; then
	serve="-serve ${NK_READ_SERVE}"
fi

# A leftover probe holding the port would fail every request this run serves,
# and the failure would look like the source's. Say whose it is instead.
if [ -n "${NK_READ_SERVE:-}" ]; then
	sh scripts/probe-port.sh "$NK_READ_SERVE"
fi

rc=0
# shellcheck disable=SC2086 # serve is either empty or one flag and its value
go run ./cmd/readercheck -script "$src" -query "$query" $serve -out "$shot" "$@" >"$log" 2>&1 || rc=$?

if [ $rc -ne 0 ]; then
	# The last real log line, not the go run wrapper's "exit status 1":
	# the reason has to name the site's answer.
	last=$(grep -E '^[0-9]{4}/[0-9]{2}/[0-9]{2} ' "$log" | tail -1 || true)
	printf 'reader-probe: %s\n' "${last:-see $log}" >&2
	exit 1
fi

# The line names the page count and how many images decoded; without it the tool
# finished for a reason other than a rendered chapter.
if [ "$layout" = 1 ]; then
	line=$(grep -E 'layout: ' "$log" | tail -1 || true)
else
	line=$(grep -E 'page title=.* images=.* decoded=[1-9][0-9]*' "$log" | tail -1 || true)
fi
if [ -z "$line" ]; then
	printf 'reader-probe: the tool reported no page state; see %s\n' "$log" >&2
	exit 1
fi

printf 'reader-probe: %s\n' "$line"
printf 'reader-probe: capture %s\n' "$shot"
