#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

version="${VERSION:-$(tr -d '[:space:]' < VERSION)}"
commit="${COMMIT:-$(git rev-parse HEAD 2>/dev/null || printf unknown)}"
build_date="${BUILD_DATE:-$(git log -1 --format=%cI 2>/dev/null || printf unknown)}"
out_dir="${OUTPUT_DIR:-$root/dist/release}"
work_dir="$root/dist/.release-work"
nfpm_version="${NFPM_VERSION:-2.46.3}"
linuxdeploy_version="${LINUXDEPLOY_VERSION:-1-alpha-20251107-1}"
create_checksums="${CREATE_CHECKSUMS:-1}"
app_icon_dir="$root/brand/logo/exports/app-icons"
macos_icon="$app_icon_dir/apace.icns"
windows_icon="$app_icon_dir/apace.ico"
linux_icon="$app_icon_dir/apace-512.png"

host_goos="$(go env GOHOSTOS)"
host_goarch="$(go env GOHOSTARCH)"

if [[ ! -d "$root/frontend/dist" ]]; then
	printf 'frontend/dist is missing; run "pnpm --dir frontend build" first\n' >&2
	exit 1
fi

for required_icon in "$macos_icon" "$windows_icon" "$linux_icon"; do
	if [[ ! -s "$required_icon" ]]; then
		printf 'missing packaged application icon %s; run "make logo"\n' "$required_icon" >&2
		exit 1
	fi
done

rm -rf "$work_dir"
mkdir -p "$out_dir" "$work_dir"
find "$out_dir" -mindepth 1 -maxdepth 1 -type f \
	\( -name 'apace_*' -o -name 'apace-web_*' -o -name 'SHA256SUMS' \) \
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

if [[ -n "${TARGETS:-}" ]]; then
	read -r -a targets <<<"$TARGETS"
else
	case "$host_goos" in
	darwin)
		targets=("darwin/amd64" "darwin/arm64")
		;;
	linux)
		targets=("linux/$host_goarch")
		;;
	windows)
		targets=("windows/$host_goarch")
		;;
	*)
		printf 'unsupported host operating system for packaging: %s\n' "$host_goos" >&2
		exit 1
		;;
	esac
fi

sha256_file() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{print $1}'
	else
		shasum -a 256 "$1" | awk '{print $1}'
	fi
}

create_archive() {
	local stage="$1"
	local destination="$2"

	COPYFILE_DISABLE=1 tar -C "$stage" -czf "$destination" .
}

sign_macos_app() {
	local app="$1"

	printf 'applying temporary macOS signature to %s\n' "$app"
	codesign --force --sign - "$app"
	codesign --verify --deep --strict --verbose=2 "$app"
}

download_checked() {
	local url="$1"
	local destination="$2"
	local expected="$3"
	local actual

	if [[ -f "$destination" ]]; then
		actual="$(sha256_file "$destination")"
		if [[ "$actual" == "$expected" ]]; then
			return
		fi
	fi

	rm -f "$destination"
	curl --fail --location --retry 5 --retry-delay 2 \
		--output "$destination" "$url"
	actual="$(sha256_file "$destination")"
	if [[ "$actual" != "$expected" ]]; then
		rm -f "$destination"
		printf 'checksum mismatch for %s: got %s, want %s\n' \
			"$url" "$actual" "$expected" >&2
		exit 1
	fi
}

linuxdeploy_asset() {
	case "$1" in
	x86_64)
		printf '%s\n' \
			"c20cd71e3a4e3b80c3483cef793cda3f4e990aca14014d23c544ca3ce1270b4d"
		;;
	aarch64)
		printf '%s\n' \
			"620095110d693282b8ebeb244a95b5e911cf8f65f76c88b4b47d16ae6346fcff"
		;;
	*)
		return 1
		;;
	esac
}

run_nfpm() {
	if command -v nfpm >/dev/null 2>&1; then
		nfpm "$@"
	else
		go run "github.com/goreleaser/nfpm/v2/cmd/nfpm@v${nfpm_version}" "$@"
	fi
}

create_linux_assets() {
	if [[ -f "$work_dir/apace.desktop" && -f "$work_dir/apace.png" ]]; then
		return
	fi

	cat >"$work_dir/apace.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=Apace
Comment=Manage temporary public tunnels
Exec=apace-desktop
Icon=apace
Terminal=false
Categories=Network;
StartupNotify=true
EOF
	cp "$linux_icon" "$work_dir/apace.png"
}

write_nfpm_config() {
	local destination="$1"
	local binary="$2"
	local goarch="$3"

	cat >"$destination" <<EOF
name: "apace"
arch: "$goarch"
platform: "linux"
version: "$version"
release: "1"
section: "net"
priority: "optional"
maintainer: "Apace <xigemax@users.noreply.github.com>"
description: "Native desktop application for managing temporary public tunnels."
vendor: "Apace"
homepage: "https://github.com/xigemax/apace"

contents:
  - src: "$binary"
    dst: "/usr/bin/apace-desktop"
    file_info:
      mode: 0755
  - src: "$work_dir/apace.desktop"
    dst: "/usr/share/applications/apace.desktop"
    file_info:
      mode: 0644
  - src: "$root/brand/logo/exports/apace-logo/apace-logo.svg"
    dst: "/usr/share/icons/hicolor/scalable/apps/apace.svg"
    file_info:
      mode: 0644
  - src: "$app_icon_dir/apace-32.png"
    dst: "/usr/share/icons/hicolor/32x32/apps/apace.png"
    file_info:
      mode: 0644
  - src: "$app_icon_dir/apace-48.png"
    dst: "/usr/share/icons/hicolor/48x48/apps/apace.png"
    file_info:
      mode: 0644
  - src: "$app_icon_dir/apace-64.png"
    dst: "/usr/share/icons/hicolor/64x64/apps/apace.png"
    file_info:
      mode: 0644
  - src: "$app_icon_dir/apace-128.png"
    dst: "/usr/share/icons/hicolor/128x128/apps/apace.png"
    file_info:
      mode: 0644
  - src: "$app_icon_dir/apace-256.png"
    dst: "/usr/share/icons/hicolor/256x256/apps/apace.png"
    file_info:
      mode: 0644
  - src: "$linux_icon"
    dst: "/usr/share/icons/hicolor/512x512/apps/apace.png"
    file_info:
      mode: 0644
  - src: "$root/README.md"
    dst: "/usr/share/doc/apace/README.md"
    file_info:
      mode: 0644
  - src: "$root/VERSION"
    dst: "/usr/share/doc/apace/VERSION"
    file_info:
      mode: 0644

depends:
  - "libgtk-4-1"
  - "libwebkitgtk-6.0-4"

overrides:
  rpm:
    depends:
      - "gtk4"
      - "webkitgtk6.0"
EOF
}

package_linux() {
	local binary="$1"
	local goarch="$2"
	local appimage_arch
	local nfpm_config
	local appimage_binary
	local appimage_build
	local appimage_output
	local appimage_name
	local appimage_tool
	local appimage_tool_sha
	local generated_appimage

	case "$goarch" in
	amd64)
		appimage_arch="x86_64"
		;;
	arm64)
		appimage_arch="aarch64"
		;;
	*)
		printf 'unsupported Linux architecture: %s\n' "$goarch" >&2
		exit 1
		;;
	esac

	create_linux_assets

	nfpm_config="$work_dir/nfpm-linux-$goarch.yaml"
	write_nfpm_config "$nfpm_config" "$binary" "$goarch"
	run_nfpm package --config "$nfpm_config" --packager deb \
		--target "$out_dir/apace_${version}_linux_${goarch}.deb"
	run_nfpm package --config "$nfpm_config" --packager rpm \
		--target "$out_dir/apace_${version}_linux_${goarch}.rpm"

	if ! command -v wails3 >/dev/null 2>&1; then
		printf 'wails3 is required to build AppImage; install the version pinned in go.mod\n' >&2
		exit 1
	fi

	appimage_build="$work_dir/appimage-$goarch"
	appimage_output="$work_dir/appimage-output-$goarch"
	mkdir -p "$appimage_build" "$appimage_output"
	appimage_binary="$appimage_build/apace-desktop"
	cp "$binary" "$appimage_binary"
	chmod 0755 "$appimage_binary"
	appimage_tool="$appimage_build/linuxdeploy-${appimage_arch}.AppImage"
	appimage_tool_sha="$(linuxdeploy_asset "$appimage_arch")"
	download_checked \
		"https://github.com/linuxdeploy/linuxdeploy/releases/download/${linuxdeploy_version}/linuxdeploy-${appimage_arch}.AppImage" \
		"$appimage_tool" "$appimage_tool_sha"
	chmod 0755 "$appimage_tool"

	wails3 generate appimage \
		-binary "$appimage_binary" \
		-icon "$work_dir/apace.png" \
		-desktopfile "$work_dir/apace.desktop" \
		-outputdir "$appimage_output" \
		-builddir "$appimage_build"

	generated_appimage="$(find "$appimage_output" -maxdepth 1 -type f -name '*.AppImage' -print -quit)"
	if [[ -z "$generated_appimage" ]]; then
		printf 'wails3 did not produce an AppImage for linux/%s\n' "$goarch" >&2
		exit 1
	fi
	appimage_name="$out_dir/apace_${version}_linux_${goarch}.AppImage"
	mv -f "$generated_appimage" "$appimage_name"
	chmod 0755 "$appimage_name"
}

for target in "${targets[@]}"; do
	if [[ "$target" != */* ]]; then
		printf 'invalid target %s; expected GOOS/GOARCH\n' "$target" >&2
		exit 1
	fi

	goos="${target%/*}"
	goarch="${target#*/}"

	desktop_ldflags=("${common_ldflags[@]}")
	if [[ "$goos" == "windows" ]]; then
		desktop_ldflags+=("-H" "windowsgui")
	fi

	if [[ "$goos" == "darwin" ]]; then
		if ! command -v hdiutil >/dev/null 2>&1; then
			printf 'macOS DMG packaging requires hdiutil; run this target on macOS\n' >&2
			exit 1
		fi
		if ! command -v iconutil >/dev/null 2>&1; then
			printf 'macOS app packaging requires iconutil from Xcode Command Line Tools\n' >&2
			exit 1
		fi
		desktop_stage="$work_dir/desktop-$goos-$goarch"
		mkdir -p "$desktop_stage"
		cp README.md VERSION "$desktop_stage/"
		ln -s /Applications "$desktop_stage/Applications"
		app_dir="$desktop_stage/Apace.app"
		mkdir -p "$app_dir/Contents/MacOS" "$app_dir/Contents/Resources"
		iconutil -c iconset "$macos_icon" -o "$work_dir/apace-$goarch.iconset"
		cp "$macos_icon" "$app_dir/Contents/Resources/apace.icns"
		CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
			go build -tags "production,purego" -trimpath -buildvcs=false \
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
	<key>CFBundleDisplayName</key>
	<string>Apace</string>
	<key>CFBundleIconFile</key>
	<string>apace.icns</string>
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
	<key>NSHumanReadableCopyright</key>
	<string>(C) 2026 Apace contributors</string>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
EOF
		plutil -lint "$app_dir/Contents/Info.plist" >/dev/null
		if [[ "$(plutil -extract CFBundleIconFile raw "$app_dir/Contents/Info.plist")" != "apace.icns" ]]; then
			printf 'macOS app bundle does not reference apace.icns\n' >&2
			exit 1
		fi
		printf 'APPL????' >"$app_dir/Contents/PkgInfo"
		sign_macos_app "$app_dir"
		dmg="$out_dir/apace_${version}_${goos}_${goarch}.dmg"
		hdiutil create -quiet -volname "Apace $version ($goarch)" \
			-srcfolder "$desktop_stage" -ov -format UDZO \
			"$dmg"
	elif [[ "$goos" == "windows" ]]; then
		if [[ ! -s "$root/cmd/apace-desktop/rsrc_windows_${goarch}.syso" ]]; then
			printf 'missing Windows resource for %s; run "make logo"\n' "$goarch" >&2
			exit 1
		fi
		desktop_binary="$out_dir/apace_${version}_${goos}_${goarch}.exe"
		CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
			go build -tags "production" -trimpath -buildvcs=false \
			-ldflags "${desktop_ldflags[*]}" \
			-o "$desktop_binary" ./cmd/apace-desktop
	elif [[ "$goos" == "linux" ]]; then
		if [[ "$host_goos" != "linux" ]]; then
			printf 'Linux packaging requires a Linux host; use the release workflow or a Linux runner\n' >&2
			exit 1
		fi
		if [[ "$host_goarch" != "$goarch" ]]; then
			printf 'Linux packaging requires a native %s runner (current runner is %s)\n' \
				"$goarch" "$host_goarch" >&2
			exit 1
		fi

		desktop_binary="$out_dir/apace_${version}_${goos}_${goarch}"
		CGO_ENABLED=1 GOOS="$goos" GOARCH="$goarch" \
			go build -tags "production" -trimpath -buildvcs=false \
			-ldflags "${desktop_ldflags[*]}" \
			-o "$desktop_binary" ./cmd/apace-desktop
		chmod 0755 "$desktop_binary"
		package_linux "$desktop_binary" "$goarch"
	else
		printf 'unsupported release target: %s\n' "$target" >&2
		exit 1
	fi

	web_stage="$work_dir/web-$goos-$goarch"
	mkdir -p "$web_stage"
	cp packaging/web/README.md "$web_stage/README.md"
	cp LICENSE VERSION "$web_stage/"
	web_binary="$web_stage/apace-web"
	if [[ "$goos" == "windows" ]]; then
		web_binary="$web_binary.exe"
	fi
	CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
		go build -trimpath -buildvcs=false \
		-ldflags "${common_ldflags[*]}" \
		-o "$web_binary" ./cmd/apace-web
	create_archive "$web_stage" \
		"$out_dir/apace-web_${version}_${goos}_${goarch}.tar.gz"
done

if [[ "$create_checksums" == "1" ]]; then
	(
		cd "$out_dir"
		if command -v sha256sum >/dev/null 2>&1; then
			find . -maxdepth 1 -type f \( -name 'apace_*' -o -name 'apace-web_*' \) -exec basename {} \; |
				sort | xargs sha256sum >SHA256SUMS
		else
			find . -maxdepth 1 -type f \( -name 'apace_*' -o -name 'apace-web_*' \) -exec basename {} \; |
				sort | xargs shasum -a 256 >SHA256SUMS
		fi
	)
fi

printf 'Release %s artifacts written to %s\n' "$version" "$out_dir"
