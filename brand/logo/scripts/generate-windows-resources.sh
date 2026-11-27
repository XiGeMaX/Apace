#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
icon="$root/brand/logo/exports/app-icons/apace.ico"
rsrc_version="${RSRC_VERSION:-0.10.2}"

if [[ ! -s "$icon" ]]; then
	printf 'missing Windows icon %s; run the logo export first\n' "$icon" >&2
	exit 1
fi

for arch in 386 amd64 arm64; do
	go run "github.com/akavel/rsrc@v${rsrc_version}" \
		-arch "$arch" \
		-ico "$icon" \
		-o "$root/cmd/apace-desktop/rsrc_windows_${arch}.syso"
done
