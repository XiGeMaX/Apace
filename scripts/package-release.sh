#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

version="${VERSION:-$(tr -d '[:space:]' < VERSION)}"
commit="${COMMIT:-$(git rev-parse HEAD 2>/dev/null || printf unknown)}"
build_date="${BUILD_DATE:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}"
out_dir="${OUTPUT_DIR:-$root/dist/release}"
work_dir="$root/dist/.release-work"

if [[ ! -d "$root/frontend/dist" ]]; then
	printf 'frontend/dist is missing; run "pnpm --dir frontend build" first\n' >&2
	exit 1
fi

rm -rf "$work_dir"
mkdir -p "$out_dir" "$work_dir"
find "$out_dir" -mindepth 1 -maxdepth 1 -type f \
	\( -name 'apace*.tar.gz' -o -name 'apace*.zip' -o -name 'SHA256SUMS' \) \
	-exec rm -f {} +
trap 'rm -rf "$work_dir"' EXIT

version_pkg="github.com/xigemax/apace/internal/version"
common_ldflags=(
	"-s"
	"-w"
	"-X" "$version_pkg.Version=$version"
	"-X" "$version_pkg.Commit=$commit"
	"-X" "$version_pkg.Date=$build_date"
)

targets=(
	"darwin/amd64"
	"darwin/arm64"
	"linux/amd64"
	"linux/arm64"
	"windows/amd64"
	"windows/arm64"
)

extension() {
	if [[ "$1" == "windows" ]]; then
		printf 'zip'
	else
		printf 'tar.gz'
	fi
}

create_archive() {
	local stage="$1"
	local destination="$2"
	if [[ "$destination" == *.zip ]]; then
		(
			cd "$stage"
			zip -q -r "$destination" .
		)
	else
		tar -C "$stage" -czf "$destination" .
	fi
}

for target in "${targets[@]}"; do
	goos="${target%/*}"
	goarch="${target#*/}"
	web_archive_ext="$(extension "$goos")"
	desktop_archive_ext="$web_archive_ext"
	if [[ "$goos" == "darwin" ]]; then
		desktop_archive_ext="zip"
	fi
	tags="production"
	if [[ "$goos" == "darwin" || "$goos" == "linux" ]]; then
		tags="production,purego"
	fi

	desktop_ldflags=("${common_ldflags[@]}")
	if [[ "$goos" == "windows" ]]; then
		desktop_ldflags+=("-H" "windowsgui")
	fi

	desktop_stage="$work_dir/desktop-$goos-$goarch"
	mkdir -p "$desktop_stage"
	cp README.md VERSION "$desktop_stage/"

	if [[ "$goos" == "darwin" ]]; then
		app_dir="$desktop_stage/Apace.app"
		mkdir -p "$app_dir/Contents/MacOS" "$app_dir/Contents/Resources"
		CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
			go build -tags "$tags" -trimpath -buildvcs=false \
			-ldflags "${desktop_ldflags[*]}" \
			-o "$app_dir/Contents/MacOS/Apace" ./cmd/apace-desktop
		cat >"$app_dir/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>zh_CN</string>
	<key>CFBundleExecutable</key>
	<string>Apace</string>
	<key>CFBundleIdentifier</key>
	<string>dev.apace.app</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>Apace</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>$version</string>
	<key>CFBundleVersion</key>
	<string>$version</string>
	<key>LSMinimumSystemVersion</key>
	<string>12.0</string>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
EOF
		printf 'APPL????' >"$app_dir/Contents/PkgInfo"
	else
		desktop_binary="$desktop_stage/apace-desktop"
		if [[ "$goos" == "windows" ]]; then
			desktop_binary="$desktop_binary.exe"
		fi
		CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
			go build -tags "$tags" -trimpath -buildvcs=false \
			-ldflags "${desktop_ldflags[*]}" \
			-o "$desktop_binary" ./cmd/apace-desktop
	fi

	create_archive "$desktop_stage" "$out_dir/apace_${version}_${goos}_${goarch}.${desktop_archive_ext}"

	web_stage="$work_dir/web-$goos-$goarch"
	mkdir -p "$web_stage"
	cp README.md VERSION "$web_stage/"
	web_binary="$web_stage/apace-web"
	if [[ "$goos" == "windows" ]]; then
		web_binary="$web_binary.exe"
	fi
	CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
		go build -trimpath -buildvcs=false \
		-ldflags "${common_ldflags[*]}" \
		-o "$web_binary" ./cmd/apace-web
	create_archive "$web_stage" "$out_dir/apace-web_${version}_${goos}_${goarch}.${web_archive_ext}"
done

(
	cd "$out_dir"
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum apace*.tar.gz apace*.zip | sort -k2 >SHA256SUMS
	else
		shasum -a 256 apace*.tar.gz apace*.zip | sort -k2 >SHA256SUMS
	fi
)

printf 'Release %s artifacts written to %s\n' "$version" "$out_dir"
