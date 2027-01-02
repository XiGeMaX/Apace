#!/usr/bin/env bash
set -Eeuo pipefail

binary_x86=""
binary_arm=""
version=""
fnpack=""
key_file=""
cert_file=""
output_dir="dist"
unsigned=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --binary-x86) binary_x86="${2:?missing value for --binary-x86}"; shift 2 ;;
    --binary-arm) binary_arm="${2:?missing value for --binary-arm}"; shift 2 ;;
    --version) version="${2:?missing value for --version}"; shift 2 ;;
    --fnpack) fnpack="${2:?missing value for --fnpack}"; shift 2 ;;
    --key-file) key_file="${2:?missing value for --key-file}"; shift 2 ;;
    --cert-file) cert_file="${2:?missing value for --cert-file}"; shift 2 ;;
    --unsigned) unsigned=true; shift ;;
    --output-dir) output_dir="${2:?missing value for --output-dir}"; shift 2 ;;
    *)
      printf 'Unknown argument: %s\n' "$1" >&2
      exit 2
      ;;
  esac
done

for required in binary_x86 binary_arm version fnpack; do
  if [[ -z "${!required}" ]]; then
    printf 'Missing required argument: %s\n' "${required}" >&2
    exit 2
  fi
done
if [[ ! "${version}" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9]+)?$ ]]; then
  printf 'fnOS package version must be MAJOR.MINOR.PATCH or MAJOR.MINOR.PATCH-REVISION: %s\n' "${version}" >&2
  exit 2
fi
if [[ ! -f "${binary_x86}" || ! -f "${binary_arm}" || ! -x "${fnpack}" ]]; then
  printf 'A packaged fnOS binary or the fnpack executable is missing.\n' >&2
  exit 2
fi
fnpack="$(cd "$(dirname "${fnpack}")" && pwd)/$(basename "${fnpack}")"
if [[ "${unsigned}" == "true" ]]; then
  if [[ -n "${key_file}" || -n "${cert_file}" ]]; then
    printf 'Use either --unsigned or both --key-file and --cert-file, not both modes.\n' >&2
    exit 2
  fi
else
  if [[ -z "${key_file}" || -z "${cert_file}" ]]; then
    printf 'Signed mode requires both --key-file and --cert-file; use --unsigned for a debug package.\n' >&2
    exit 2
  fi
  if [[ ! -f "${key_file}" || ! -f "${cert_file}" ]]; then
    printf 'The configured fnOS signing files are missing.\n' >&2
    exit 1
  fi
  key_file="$(cd "$(dirname "${key_file}")" && pwd)/$(basename "${key_file}")"
  cert_file="$(cd "$(dirname "${cert_file}")" && pwd)/$(basename "${cert_file}")"
fi

"${fnpack}" --help >/dev/null
"${fnpack}" cert --help >/dev/null
"${fnpack}" build --help >/dev/null

x86_description="$(file "${binary_x86}")"
arm_description="$(file "${binary_arm}")"
[[ "${x86_description}" == *"ELF"* && "${x86_description}" == *"x86-64"* && "${x86_description}" == *"statically linked"* ]] ||
  { printf 'The x86 payload is not a static x86-64 Linux ELF binary.\n' >&2; exit 1; }
[[ "${arm_description}" == *"ELF"* && "${arm_description}" == *"ARM"* && "${arm_description}" == *"aarch64"* && "${arm_description}" == *"statically linked"* ]] ||
  { printf 'The ARM payload is not a static AArch64 Linux ELF binary.\n' >&2; exit 1; }

stage="$(mktemp -d "${RUNNER_TEMP:-/tmp}/apace-fnos-stage.XXXXXX")"
package_work="$(mktemp -d "${RUNNER_TEMP:-/tmp}/apace-fnos-pack.XXXXXX")"
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
fnos_icon="${repo_root}/brand/logo/exports/app-icons/apace-256.png"
cleanup() {
  rm -rf -- "${stage}" "${package_work}"
}
trap cleanup EXIT

[[ -s "${fnos_icon}" ]] ||
  { printf 'The 256 px fnOS application icon is missing: %s\n' "${fnos_icon}" >&2; exit 1; }

cp -R "${repo_root}/packaging/fnos/template/." "${stage}/"
install -d -m 0755 "${stage}/app"
install -m 0755 "${binary_x86}" "${stage}/app/apace-fnos-x86"
install -m 0755 "${binary_arm}" "${stage}/app/apace-fnos-arm"
install -m 0644 "${fnos_icon}" "${stage}/ICON.PNG"
install -m 0644 "${fnos_icon}" "${stage}/ICON_256.PNG"
install -m 0644 "${fnos_icon}" "${stage}/app/ui/images/icon_64.png"
install -m 0644 "${fnos_icon}" "${stage}/app/ui/images/icon_256.png"
chmod 0755 "${stage}"/cmd/*
for script in main install_init install_callback upgrade_init upgrade_callback uninstall_init uninstall_callback config_init config_callback; do
  [[ -x "${stage}/cmd/${script}" ]] || { printf 'Missing lifecycle script: %s\n' "${script}" >&2; exit 1; }
done

python3 - "${stage}/manifest.in" "${stage}/manifest" "${version}" <<'PY'
import pathlib
import sys

source = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")
rendered = (
    source.replace("@VERSION@", sys.argv[3])
    .replace("@PLATFORM@", "all")
    .replace("@CHANGELOG@", f"Apace {sys.argv[3]} for fnOS.")
)
pathlib.Path(sys.argv[2]).write_text(rendered, encoding="utf-8")
PY
rm "${stage}/manifest.in"

python3 - "${stage}/manifest" "${version}" <<'PY'
import pathlib
import sys

values = {}
for line in pathlib.Path(sys.argv[1]).read_text(encoding="utf-8").splitlines():
    key, separator, value = line.partition("=")
    if separator:
        values[key.strip()] = value.strip()
required = {
    "appname": "apace",
    "version": sys.argv[2],
    "platform": "all",
    "os_min_version": "1.1.3100",
    "checkport": "false",
    "ctl_stop": "true",
    "desktop_uidir": "ui",
    "desktop_applaunchname": "apace.main",
    "disable_authorization_path": "true",
}
for key, expected in required.items():
    if values.get(key) != expected:
        raise SystemExit(
            f"manifest {key} must be {expected!r}, got {values.get(key)!r}"
        )
PY

for document in \
  "${stage}/app/ui/config" \
  "${stage}/config/privilege" \
  "${stage}/config/resource" \
  "${stage}/wizard/uninstall"; do
  python3 -m json.tool "${document}" >/dev/null
done

python3 - "${stage}/app/ui/config" "${stage}/config/privilege" <<'PY'
import json
import pathlib
import sys

config = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
entry = config.get(".url", {}).get("apace.main")
expected = {
    "icon": "images/icon_{0}.png",
    "type": "iframe",
    "gatewayPrefix": "/app/apace",
    "gatewaySocket": "app.sock",
    "url": "/app/apace",
}
if not isinstance(entry, dict):
    raise SystemExit("app/ui/config is missing the apace.main entry")
for key, value in expected.items():
    if entry.get(key) != value:
        raise SystemExit(
            f"apace.main {key} must be {value!r}, got {entry.get(key)!r}"
        )
privilege = json.loads(pathlib.Path(sys.argv[2]).read_text(encoding="utf-8"))
if privilege.get("defaults", {}).get("run-as") != "package":
    raise SystemExit("config/privilege must run the service as the package user")
PY

while IFS=: read -r expected_size relative_path; do
  icon="${stage}/${relative_path}"
  python3 - "${icon}" "${expected_size}" <<'PY'
import pathlib
import struct
import sys

path = pathlib.Path(sys.argv[1])
expected_size = int(sys.argv[2])
data = path.read_bytes()
if len(data) > 1024 * 1024:
    raise SystemExit(f"{path.name} exceeds 1024 KiB")
if len(data) < 24 or data[:8] != b"\x89PNG\r\n\x1a\n" or data[12:16] != b"IHDR":
    raise SystemExit(f"{path.name} is not a PNG")
width, height = struct.unpack(">II", data[16:24])
if (width, height) != (expected_size, expected_size):
    raise SystemExit(
        f"{path.name} must be {expected_size}x{expected_size}, got {width}x{height}"
    )
PY
done <<'EOF'
256:ICON.PNG
256:ICON_256.PNG
256:app/ui/images/icon_256.png
256:app/ui/images/icon_64.png
EOF

build_args=(build --directory "${stage}")
signature_suffix=""
if [[ -n "${key_file}" ]]; then
  build_args+=(
    --key "${key_file}"
    --cert "${cert_file}"
  )
else
  build_args+=(--nosign)
  signature_suffix="-unsigned"
fi

(
  cd "${package_work}"
  env \
    -u FNOS_SIGNING_KEY_B64 \
    -u FNOS_SIGNING_CERT_B64 \
    -u FNOS_SIGNING_KEY \
    -u FNOS_SIGNING_CERT \
    "${fnpack}" "${build_args[@]}"
)

shopt -s nullglob
packages=("${package_work}"/*.fpk)
if [[ "${#packages[@]}" -ne 1 ]]; then
  printf 'fnpack did not produce exactly one FPK.\n' >&2
  exit 1
fi

mkdir -p "${output_dir}"
output="${output_dir}/apace_${version}_fnos_all${signature_suffix}.fpk"
checksum="${output}.sha256"
if [[ -e "${output}" || -L "${output}" || -e "${checksum}" || -L "${checksum}" ]]; then
  printf 'Refusing to overwrite an existing fnOS package output: %s\n' "${output}" >&2
  exit 1
fi
install -m 0644 "${packages[0]}" "${output}"
test -s "${output}"

output_name="${output##*/}"
if command -v sha256sum >/dev/null 2>&1; then
  (cd "${output_dir}" && sha256sum "${output_name}") > "${checksum}"
elif command -v shasum >/dev/null 2>&1; then
  (cd "${output_dir}" && shasum -a 256 "${output_name}") > "${checksum}"
else
  printf 'A SHA-256 tool (sha256sum or shasum) is required to checksum the FPK.\n' >&2
  rm -f -- "${output}"
  exit 1
fi
test -s "${checksum}"
printf '%s\n%s\n' "${output}" "${checksum}"
