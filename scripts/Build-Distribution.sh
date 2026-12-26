#!/usr/bin/env bash

# SPDX-License-Identifier: Apache-2.0
# Copyright Noble Factor. All rights reserved.

# Build-Distribution.sh - Build the archives of a release into dist, one for each platform
# for documentation: Build-Distribution.sh --help

set -o errexit -o errtrace -o nounset -o pipefail

# Declare-BashScript's functions and constants this script uses, as NobleFactor/noblefactor-engprod b80ddfd4 has them,
# copied by hand: nothing here sources the helper (#1037). Copy them again when this script needs a newer one.

readonly EX_USAGE=64       # command line usage error
readonly EX_UNAVAILABLE=69 # service unavailable (missing dependency)
readonly EX_SOFTWARE=70    # internal software error
readonly HEAVY_BALLOT='✘'
script_name="$(basename "$0")" && readonly script_name

# Set-Traps sends ERR, HUP, INT and TERM to on_error_or_interrupt, and EXIT to the cleanup function a script names.
#
# A script calls it once, after its cleanup function is defined and before its arguments are parsed: an early exit
# with EXIT naming a function not yet defined fails with "command not found". A script with nothing to undo calls it
# with no argument (#268).
#
# Parameters:
#   - `$1`: the name of the cleanup function EXIT runs; optional.
#
# Returns:
#   - 0.
# shellcheck disable=SC2120 # The cleanup is optional: a script with nothing to undo calls Set-Traps bare (#289).
function Set-Traps {
    trap 'on_error_or_interrupt ERR' ERR
    trap 'on_error_or_interrupt HUP' HUP
    trap 'on_error_or_interrupt INT' INT
    trap 'on_error_or_interrupt TERM' TERM
    # shellcheck disable=SC2064 # The cleanup's name is expanded now, by design: it is what EXIT runs.
    if [[ -n ${1:-} ]]; then trap "$1" EXIT; fi
}

# error prints a message to stderr in the helper's error form, and ends the script with the given status unless it is 0.
#
# The form is `[<script name>] [✘] <message>`, the ✘ in red. A status of 0 makes the message a warning: it is printed,
# and the script carries on.
#
# Parameters:
#   - `$1`: the exit status; 0 prints the message and returns.
#   - `${@:2}`: the message, its words joined by spaces.
#
# Returns:
#   - 0 when `$1` is 0; otherwise it does not return: the script exits with `$1`.
function error {
    local status=$1
    shift 1
    printf '[%s] [\033[31m%s\033[0m] %s\n' "$script_name" "$HEAVY_BALLOT" "$*" >&2
    if ((status != 0)); then
        exit "$status"
    fi
}

# note prints an informational message to stderr in the helper's form, unless SILENT is set.
#
# The form is `[<script name>] [+] <message>`.
#
# Parameters:
#   - `$@`: the message, its words joined by spaces.
#
# Returns:
#   - 0.
function note {
    if [[ -n ${SILENT:-} ]]; then
        return
    fi
    printf "[%s] [+] %s\n" "$script_name" "$*" >&2
}

# on_error_or_interrupt reports a failure or a signal that ends the script, once, in error's own form (#268).
#
# A failure the script tolerates, under set +o errexit, ends nothing and goes unreported. Inside a subshell, the shell
# that started it reports the failure when the command holding the subshell fails. A signal ends the script with 128
# plus its number, so the EXIT trap's cleanup runs. Set-Traps installs it; a script does not call it itself.
#
# Parameters:
#   - `$1`: the trapped event: ERR, HUP, INT or TERM.
#
# Returns:
#   - 0 for a failure under set +o errexit; otherwise it does not return: a subshell exits with the failure's status,
#     unreported, and the script exits with the failing command's status, or 128 plus the signal's number.
function on_error_or_interrupt {
    local status=$? event=$1

    case $event in
        ERR)
            [[ $- == *e* ]] || return 0
            ((BASH_SUBSHELL == 0)) || exit "$status"
            error "$status" "exited with status ${status} at line ${BASH_LINENO[0]}: ${BASH_COMMAND}"
            ;;
        HUP | INT | TERM)
            error $((128 + $(kill -l "$event"))) "interrupted by SIG${event}"
            ;;
    esac
}

# usage prints how to run the script, and what it does.
#
# Parameters:
#   - none.
#
# Returns:
#   - 0.
function usage {
    cat <<'TEXT'
Usage: scripts/Build-Distribution.sh [--help] <version> <products> <platforms> [<go build flag>...]

Builds the archives of a release into dist, one for each platform, and removes what dist held before. make dist-all
runs it. <products> and <platforms> are lists with spaces, such as "lore star writ" and "linux/amd64 windows/arm64".

A rebuild of a commit gives the same bytes (#980). -trimpath leaves the build's folder out of each program, and every
file in an archive has the commit's time, in name order, owned by 0:0. That takes GNU tar, for --sort and --mtime, and
GNU touch, for --date.

Exits 64 on a usage error, 69 when tar isn't GNU's, and 70 when an archive holds more or less than the products and
star's extensions.
TEXT
}

Set-Traps

if [[ "${1:-}" == '--help' || "${1:-}" == '-h' ]]; then
    usage
    exit 0
fi
if [[ $# -lt 3 ]]; then
    usage >&2
    error $EX_USAGE "expected a version, the products and the platforms"
fi

readonly version="$1"
read -r -a products <<<"$2"
read -r -a platforms <<<"$3"
shift 3
readonly products platforms

cd "$(dirname "${BASH_SOURCE[0]}")/.."

tar_version="$(tar --version 2>&1 || true)"
if [[ "${tar_version}" != *'GNU tar'* ]]; then
    error $EX_UNAVAILABLE "a reproducible archive needs GNU tar; tar is: ${tar_version%%$'\n'*}"
fi

epoch="$(git log -1 --format=%ct)"
extensions="$(git ls-files star/extensions | sed 's|^|share/devlore/|')"
readonly epoch extensions

# Emptied first, because `make checksums` hashes every archive that it finds here (#1034).
rm -rf dist
mkdir -p dist

for platform in "${platforms[@]}"; do
    os="${platform%/*}"
    arch="${platform#*/}"
    ext=''
    archive_ext='tar.gz'
    if [[ "${os}" == 'windows' ]]; then
        ext='.exe'
        archive_ext='zip'
    fi
    archive="devlore-cli_${version}_${os}_${arch}.${archive_ext}"
    stage="dist/.stage-${os}-${arch}"
    mkdir -p "${stage}/share/devlore"

    note "building ${platform}"
    binaries=()
    for product in "${products[@]}"; do
        GOOS="${os}" GOARCH="${arch}" CGO_ENABLED=0 \
            go build -trimpath "$@" -o "${stage}/${product}${ext}" "./cmd/${product}"
        binaries+=("${product}${ext}")
    done

    # star's extensions travel at share/devlore/star/extensions, where star looks for them under its prefix (#918). Only
    # tracked files, so nothing of a dirty checkout gets into an archive.
    git ls-files -z star/extensions | tar --null -T - -cf - | tar -xf - -C "${stage}/share/devlore"

    if [[ "${archive_ext}" == 'tar.gz' ]]; then
        tar --sort=name --mtime="@${epoch}" --owner=0 --group=0 --numeric-owner \
            -cf - -C "${stage}" "${binaries[@]}" share | gzip -n >"dist/${archive}"
        listed="$(tar -tzf "dist/${archive}")"
    else
        find "${stage}" -exec touch --no-dereference --date="@${epoch}" {} +
        (cd "${stage}" && find "${binaries[@]}" share | LC_ALL=C sort | TZ=UTC zip -q -X -@ "../${archive}")
        listed="$(unzip -Z1 "dist/${archive}")"
    fi

    # The archive holds the products and the tracked extensions, and nothing else. comm lists what is missing and, after
    # a tab, what doesn't belong there. Not every system has a diff.
    expected="$(printf '%s\n' "${binaries[@]}" "${extensions}" | LC_ALL=C sort)"
    found="$(grep -v '/$' <<<"${listed}" | LC_ALL=C sort)"
    wrong="$(LC_ALL=C comm -3 <(echo "${expected}") <(echo "${found}"))"
    [[ -z "${wrong}" ]] ||
        error $EX_SOFTWARE "dist/${archive} lacks these files or, after a tab, has them besides:"$'\n'"${wrong}"
    rm -rf "${stage}"
done
