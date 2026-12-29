#!/usr/bin/env bash
# Deploys one version of both images and restores the previous ones if either is unhealthy.
# The CI key can run only this script, and sends "deploy <commit SHA>".
# Output appears in public GitHub logs, so never print container logs or .env here.
set -euo pipefail

REGISTRY=ghcr.io/nicholas1811
NAMES=(bus-backend bus-frontend)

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

declare -A old new
# Pull everything before changing anything, so a failed pull leaves the app as it was.
for name in "${NAMES[@]}"; do
	old[$name]=$(image_id "$name:current")
	docker pull --quiet "$REGISTRY/$name:$version"
	new[$name]=$(image_id "$REGISTRY/$name:$version")
done
for name in "${NAMES[@]}"; do
	docker tag "${new[$name]}" "$name:current"
done

if start; then
	for name in "${NAMES[@]}"; do
		if [[ -n ${old[$name]} && ${old[$name]} != "${new[$name]}" ]]; then
			stale=$(image_id "$name:previous")
			docker tag "${old[$name]}" "$name:previous"
			if [[ -n $stale && $stale != "${old[$name]}" && $stale != "${new[$name]}" ]]; then
				docker image rm --force "$stale" >/dev/null || true
			fi
		fi
	done
	echo "deployed $version"
	exit 0
fi

echo "$version is unhealthy; run 'docker compose logs' on the server to see why" >&2
restored=false
for name in "${NAMES[@]}"; do
	if [[ -n ${old[$name]} && ${old[$name]} != "${new[$name]}" ]]; then
		docker tag "${old[$name]}" "$name:current"
		restored=true
	fi
done
if ! $restored; then
	echo "there is no earlier version to restore" >&2
	exit 1
fi
if start; then
	echo "restored the previous version" >&2
else
	echo "restored the previous version, but not everything is healthy" >&2
fi
exit 1
