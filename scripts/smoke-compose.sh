#!/usr/bin/env bash
# Usage: scripts/smoke-compose.sh
# Builds the image and tries compose.yaml as README.md describes it, with its
# own project name and port, then deletes all of it. Never prints a password.
set -euo pipefail
cd "$(dirname "$0")/.."

export COMPOSE_PROJECT_NAME=gidora-smoke GIDORA_VERSION=smoke GIDORA_PORT=${GIDORA_PORT:-18490}
site=http://127.0.0.1:$GIDORA_PORT
work=$(mktemp -d)
finish() {
	status=$?
	[ "$status" = 0 ] || docker compose logs --tail 50 gidora db || true
	docker compose down --volumes || status=1
	docker image rm ghcr.io/occupysaas/gidora:smoke || status=1
	rm -rf "$work"
	exit "$status"
}
trap finish EXIT

# sign_in <password> prints the HTTP status.
sign_in() {
	printf '{"email":"ada@example.com","password":"%s"}' "$1" |
		curl -sS -o "$work/answer" -c "$work/cookies" -w '%{http_code}' \
			-H 'Content-Type: application/json' --data @- "$site/rest/gidora/1/session"
}
# demo [arguments] loads the demo and prints its password.
demo() {
	docker compose run --rm -T gidora demo "$@" | sed -n 's/^The password for all of them.*: //p'
}

docker compose up -d --build
curl -sS --fail --retry 60 --retry-delay 2 --retry-all-errors "$site/healthz"
echo

echo "Load the demo and sign in"
first=$(demo)
[ -n "$first" ]
[ "$(sign_in "$first")" = 200 ]
curl -sS --fail -b "$work/cookies" "$site/rest/api/3/project/search" | grep -q '"key"'

echo "Start the demo over"
second=$(demo -reset)
[ "$(sign_in "$first")" = 401 ]
[ "$(sign_in "$second")" = 200 ]

echo "Add an account, which the demo then leaves alone"
printf 'correct horse battery\n' |
	docker compose run --rm -T gidora add-user -email you@example.com -name "Your name" -admin
if demo -reset; then echo "The demo deleted someone's account"; exit 1; fi
[ "$(sign_in "$second")" = 200 ]

echo "Stopping keeps the data"
docker compose down
docker compose up -d
curl -sS --fail --retry 60 --retry-delay 2 --retry-all-errors "$site/healthz"
[ "$(sign_in "$second")" = 200 ]

echo "The image has its licences"
docker compose cp gidora:/licenses "$work/"
for file in LICENSE NOTICE THIRD-PARTY-LICENSES.txt; do [ -s "$work/licenses/$file" ]; done
echo "All good"
