#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Noble Factor. All rights reserved.
#
# Test-GeneratedCode.sh - Checks that git holds the code that star generates.
#
# Usage: Test-GeneratedCode.sh
#
# `make quality-gate` runs this at the checkout's root, after a build that has generated all the code. A file that git
# doesn't know is as wrong as one that differs: a build on Windows uses the committed code, and would go without it. git
# diff says nothing about such a file.

set -o errexit -o nounset -o pipefail

if [[ $# -ne 0 ]]; then
    echo "usage: ${0##*/}" >&2
    exit 64
fi

readonly generated=('*.gen.go' '*.gen_test.go')

status=0
if ! git --no-pager diff --exit-code -- "${generated[@]}"; then
    echo "${0##*/}: the code above differs from what star generates. Add what the build wrote." >&2
    status=1
fi

unknown="$(git ls-files --others --exclude-standard -- "${generated[@]}")"
if [[ -n "${unknown}" ]]; then
    printf '%s: git lacks these generated files. Add them:\n%s\n' "${0##*/}" "${unknown}" >&2
    status=1
fi
exit "${status}"
