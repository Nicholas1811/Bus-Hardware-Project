#!/usr/bin/env bash
# Deploys one version of the image and restores the previous one if it is unhealthy.
# The CI key can run only this script, and sends "deploy <commit SHA>".
# Output appears in public GitHub logs, so never print container logs or .env here.
set -euo pipefail

IMAGE=ghcr.io/nicholas1811/bus-backend
CURRENT=bus-backend:current
PREVIOUS=bus-backend:previous

cd "$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")"

request=${SSH_ORIGINAL_COMMAND:-$*}
if [[ ! $request =~ ^deploy\ ([0-9a-f]{40})$ ]]; then
	echo "usage: deploy <40-character commit SHA>" >&2
	exit 2
fi
version=${BASH_REMATCH[1]}

exec 9>.deploy.lock
flock -w 300 9 || { echo "another deploy is still running" >&2; exit 1; }

image_id() { docker image inspect --format '{{.Id}}' "$1" 2>/dev/null || true; }
start() { docker compose up -d --wait --wait-timeout 120; }

old=$(image_id "$CURRENT")
docker pull --quiet "$IMAGE:$version"
new=$(image_id "$IMAGE:$version")
docker tag "$new" "$CURRENT"

if start; then
	if [[ -n $old && $old != "$new" ]]; then
		stale=$(image_id "$PREVIOUS")
		docker tag "$old" "$PREVIOUS"
		if [[ -n $stale && $stale != "$old" && $stale != "$new" ]]; then
			docker image rm --force "$stale" >/dev/null || true
		fi
	fi
	echo "deployed $version"
	exit 0
fi

echo "$version is unhealthy; run 'docker compose logs' on the server to see why" >&2
if [[ -z $old || $old == "$new" ]]; then
	echo "there is no earlier version to restore" >&2
	exit 1
fi
docker tag "$old" "$CURRENT"
if start; then
	echo "restored the previous version" >&2
else
	echo "the previous version is unhealthy too" >&2
fi
exit 1
