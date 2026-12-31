#!/bin/sh
# Runs a windows/amd64 test binary for `go test -exec`. The module and the
# binary's directory keep their host paths, so tests find their files and the
# test log lands where the go command reads it.
set -e
root="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(dirname "$1")"
exec docker run --rm --init -v "$root:$root:ro" -v "$work:$work" -w "$PWD" minivm-wine "$@"
