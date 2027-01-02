#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd -- "$(dirname -- "$0")/../.." && pwd)"
cd "${repo_root}"

fail() {
  printf '%s\n' "$1" >&2
  exit 1
}

file_list() {
  local goos="$1"
  local pkg="$2"
  GOOS="${goos}" GOARCH=amd64 go list -f '{{join .GoFiles " "}}' "${pkg}"
}

require_file() {
  local files="$1"
  local want="$2"
  local label="$3"
  [[ " ${files} " == *" ${want} "* ]] || fail "${label} must compile ${want} only on its own platform profile: ${files}"
}

forbid_file() {
  local files="$1"
  local unwanted="$2"
  local label="$3"
  [[ " ${files} " != *" ${unwanted} "* ]] || fail "${label} leaked ${unwanted} into the wrong platform profile: ${files}"
}

check_default_graphs() {
  if go list ./internal/fnos >/dev/null 2>&1; then
    fail "internal/fnos must not be part of the default build"
  fi
  if go list ./cmd/apace-fnos >/dev/null 2>&1; then
    fail "cmd/apace-fnos must not be part of the default build"
  fi
  local entry dependencies
  for entry in ./cmd/apace-web ./cmd/apace-desktop; do
    dependencies="$(go list -deps "${entry}")"
    if grep -Fq '/internal/fnos' <<<"${dependencies}"; then
      fail "${entry} unexpectedly depends on internal/fnos"
    fi
  done
  printf '%s\n' 'default dependency graphs exclude internal/fnos and cmd/apace-fnos'
}

check_os_profile() {
  local goos="$1"
  local config_files desktop_files core_files dependencies

  config_files="$(file_list "${goos}" ./internal/config)"
  desktop_files="$(file_list "${goos}" ./cmd/apace-desktop)"
  core_files="$(file_list "${goos}" ./internal/provider/core)"

  require_file "${config_files}" "paths_${goos}.go" "internal/config (${goos})"
  require_file "${desktop_files}" "menu_${goos}.go" "cmd/apace-desktop (${goos})"
  require_file "${desktop_files}" "options_${goos}.go" "cmd/apace-desktop (${goos})"

  local other
  for other in darwin windows linux; do
    [[ "${other}" == "${goos}" ]] && continue
    forbid_file "${config_files}" "paths_${other}.go" "internal/config (${goos})"
    forbid_file "${desktop_files}" "menu_${other}.go" "cmd/apace-desktop (${goos})"
    forbid_file "${desktop_files}" "options_${other}.go" "cmd/apace-desktop (${goos})"
  done

  if [[ "${goos}" == "windows" ]]; then
    require_file "${core_files}" "executable_windows.go" "internal/provider/core (${goos})"
    forbid_file "${core_files}" "executable_other.go" "internal/provider/core (${goos})"
  else
    require_file "${core_files}" "executable_other.go" "internal/provider/core (${goos})"
    forbid_file "${core_files}" "executable_windows.go" "internal/provider/core (${goos})"
  fi

  if GOOS="${goos}" GOARCH=amd64 go list ./cmd/apace-fnos >/dev/null 2>&1; then
    fail "cmd/apace-fnos leaked into the default ${goos} build"
  fi
  dependencies="$(GOOS="${goos}" GOARCH=amd64 go list -deps ./cmd/apace-desktop)"
  if grep -Fq '/internal/fnos' <<<"${dependencies}"; then
    fail "${goos} desktop graph unexpectedly depends on internal/fnos"
  fi
  printf '%s\n' "${goos} profile compiles only its own platform files"
}

check_web_portable() {
  [[ -f frontend/dist/index.html ]] || fail "frontend/dist is missing; run pnpm --dir frontend build first"
  [[ -f frontend/dist/app/app.js ]] || fail "frontend/dist/app/app.js is missing"
  if grep -Eq '(href|src)="/[^/]' frontend/dist/index.html; then
    fail "frontend/dist/index.html contains a root-absolute asset path"
  fi
  if grep -Eq "fetch\\('/ui-api|EventSource\\('/ui-api" frontend/dist/app/app.js; then
    fail "frontend/dist/app/app.js contains a root-absolute Web API path"
  fi
  printf '%s\n' 'web distribution is base-path portable'
}

check_runtime_identity() {
  local entry
  for entry in cmd/apace-desktop/main.go cmd/apace-web/main.go cmd/apace-fnos/main.go; do
    [[ -f "${entry}" ]] || fail "missing entrypoint ${entry}"
    grep -Fq 'runuser.EnsureUnprivileged(' "${entry}" || fail "${entry} must refuse privileged execution"
    grep -Fq 'runuser.HardenUmask()' "${entry}" || fail "${entry} must restrict new file permissions"
  done
  printf '%s\n' 'entrypoints enforce non-privileged identity and private file permissions'
}

mode="${1:-all}"
case "${mode}" in
  go-default) check_default_graphs ;;
  go-darwin) check_os_profile darwin ;;
  go-windows) check_os_profile windows ;;
  go-linux) check_os_profile linux ;;
  web-portable) check_web_portable ;;
  runtime-identity) check_runtime_identity ;;
  all)
    check_default_graphs
    check_os_profile darwin
    check_os_profile windows
    check_os_profile linux
    check_web_portable
    check_runtime_identity
    ;;
  *)
    printf 'usage: %s {go-default|go-darwin|go-windows|go-linux|web-portable|runtime-identity|all}\n' "$0" >&2
    exit 2
    ;;
esac
