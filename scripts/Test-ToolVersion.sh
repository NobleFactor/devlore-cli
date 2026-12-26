#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Noble Factor. All rights reserved.
#
# Test-ToolVersion.sh - Checks that the tool on PATH is the version that the Makefile names.
#
# Usage: Test-ToolVersion.sh golangci-lint|gocyclo <version>
#
# `make golangci-lint-pinned` and `make gocyclo-pinned` run this. Two versions disagree about the same source:
# golangci-lint 2.13.1 found four real faults that 2.12.2 didn't (#669).

set -o errexit -o nounset -o pipefail

if [[ $# -ne 2 ]]; then
    echo "usage: ${0##*/} golangci-lint|gocyclo <version>" >&2
    exit 64
fi
readonly tool="$1" version="$2"

case "${tool}" in
    golangci-lint)
        found="$(golangci-lint version --short 2>/dev/null || true)"
        ;;
    gocyclo)
        # gocyclo can't name its version, but Go writes the module's into each program.
        found="$(go version -m "$(type -P gocyclo)" 2>/dev/null | awk '$1 == "mod" { print $3 }' || true)"
        ;;
    *)
        echo "${0##*/}: no way to ask ${tool} for its version" >&2
        exit 64
        ;;
esac

if [[ "${found#v}" != "${version#v}" ]]; then
    echo "${0##*/}: ${tool} on PATH is ${found:-missing}, expected ${version}." >&2
    exit 1
fi
