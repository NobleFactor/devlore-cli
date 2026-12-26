#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Noble Factor. All rights reserved.
#
# Build-Distribution.sh - Builds the archives of a release into dist, one for each platform.
#
# Usage: Build-Distribution.sh <version> <products> <platforms> [<go build flag>...]
#
# `make dist-all` runs this at the checkout's root. <products> and <platforms> are lists with spaces, such as
# "lore star writ" and "linux/amd64 windows/arm64".
#
# A rebuild of a commit gives the same bytes (#980). -trimpath leaves the build's folder out of each program, and every
# file in an archive has the commit's time, in name order, owned by 0:0. That takes GNU tar, for --sort and --mtime, and
# GNU touch, for --date.

set -o errexit -o nounset -o pipefail

if [[ $# -lt 3 ]]; then
    echo "usage: ${0##*/} <version> <products> <platforms> [<go build flag>...]" >&2
    exit 64
fi
readonly version="$1"
read -r -a products <<<"$2"
read -r -a platforms <<<"$3"
shift 3
readonly products platforms

tar_version="$(tar --version 2>&1 || true)"
if [[ "${tar_version}" != *'GNU tar'* ]]; then
    echo "${0##*/}: a reproducible archive needs GNU tar; tar is: ${tar_version%%$'\n'*}" >&2
    exit 1
fi

epoch="$(git log -1 --format=%ct)"
mapfile -t extensions < <(git ls-files star/extensions)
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

    echo "Building ${os}/${arch}..."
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

    # The archive holds the products and the tracked extensions, and nothing else.
    expected="$(printf '%s\n' "${binaries[@]}" "${extensions[@]/#/share/devlore/}" | LC_ALL=C sort)"
    actual="$(grep -v '/$' <<<"${listed}" | LC_ALL=C sort)"
    if [[ "${expected}" != "${actual}" ]]; then
        echo "${0##*/}: dist/${archive} does not hold exactly the products and star's extensions" >&2
        diff <(printf '%s\n' "${expected}") <(printf '%s\n' "${actual}") |
            sed -n 's/^< /  missing: /p; s/^> /  extra:   /p' >&2
        exit 1
    fi
    rm -rf "${stage}"
done
