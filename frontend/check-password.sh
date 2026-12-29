#!/bin/sh
# Runs before nginx starts. Letters and digits only, because nginx reads other characters
# as syntax; long, because the page is public and guesses are not limited.
if ! printf '%s' "$APP_PASSWORD" | grep -Eqx '[A-Za-z0-9]{24,64}'; then
	echo "APP_PASSWORD must be 24 to 64 letters and digits. Create one with: openssl rand -hex 24" >&2
	exit 1
fi
