#!/usr/bin/env bash
# Usage: scripts/test-server.sh <part> <parts>
# Runs one part of the tests in internal/server, which take longest. Each test is
# in exactly one part, also a new one.
set -euo pipefail
cd "$(dirname "$0")/.."
part=${1:?part} parts=${2:?parts}

go test -race -c -o "${RUNNER_TEMP:-/tmp}/server.test" ./internal/server
cd internal/server
names=$("${RUNNER_TEMP:-/tmp}/server.test" -test.list . | awk -v part="$part" -v parts="$parts" 'NR % parts == part % parts')
[ -n "$names" ]
echo "$(wc -l <<<"$names") tests"
exec "${RUNNER_TEMP:-/tmp}/server.test" -test.timeout 12m -test.run "^($(paste -sd '|' <<<"$names"))\$"
