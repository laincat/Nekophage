#!/bin/sh
# Fails when a TCP port is already taken, naming what holds it.
#
#   sh scripts/probe-port.sh 18731
#
# The reader probes serve one page on loopback. A fixture left behind by an
# earlier run keeps the port, and every probe then fails at "bind" — a wall of
# FAILs that look exactly like a regression but say nothing about the app. This
# stops before any of them run. lsof, ss and netstat are tried in turn because
# the probes run on macOS, Linux and Windows (Git Bash), and each tool reports
# the owner its own way.
set -eu

port=${1:?usage: probe-port.sh <port>}

owner() {
	if command -v lsof >/dev/null 2>&1; then
		pid=$(lsof -nP -iTCP:"$port" -sTCP:LISTEN -t 2>/dev/null | head -n 1 || true)
		if [ -n "$pid" ]; then
			printf '%s\n' "$pid"
			return 0
		fi
	fi
	if command -v ss >/dev/null 2>&1; then
		pid=$(ss -ltnp 2>/dev/null | grep -E "[:.]$port[[:space:]]" | sed -n 's/.*pid=\([0-9][0-9]*\).*/\1/p' | head -n 1 || true)
		if [ -n "$pid" ]; then
			printf '%s\n' "$pid"
			return 0
		fi
	fi
	if command -v netstat >/dev/null 2>&1; then
		pid=$(netstat -ano 2>/dev/null | grep -E "[:.]$port[[:space:]]" | grep -i listen | awk '{print $NF}' | head -n 1 || true)
		if [ -n "$pid" ]; then
			printf '%s\n' "$pid"
			return 0
		fi
	fi
	return 0
}

pid=$(owner)
if [ -n "$pid" ]; then
	name=$(ps -p "$pid" -o comm= 2>/dev/null | head -n 1 || true)
	if [ -n "$name" ]; then
		printf 'FAIL  port %s is already in use by pid %s (%s)\n' "$port" "$pid" "$name" >&2
	else
		printf 'FAIL  port %s is already in use by pid %s\n' "$port" "$pid" >&2
	fi
	printf '      A leftover probe fixture holds it, so every probe would fail at\n' >&2
	printf '      "bind" for a reason that is not the product. Stop pid %s and rerun.\n' "$pid" >&2
	exit 1
fi
