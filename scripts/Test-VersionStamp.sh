#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Noble Factor. All rights reserved.
#
# Test-VersionStamp.sh - Checks that a program carries the version and the channel that its build computed.
#
# Usage: Test-VersionStamp.sh <program> <version> <channel> <pre-release>
#
# `make build` runs this on build/writ. The linker says nothing about an -X flag for a symbol that doesn't exist, so
# this asks the program what it carries. A local build has no channel: then <channel> and <pre-release> are empty.

set -o errexit -o nounset -o pipefail

if [[ $# -ne 4 ]]; then
    echo "usage: ${0##*/} <program> <version> <channel> <pre-release>" >&2
    exit 64
fi
readonly program="$1" version="$2" channel="$3" prerelease="${4:-false}"

# Ends the script when a program doesn't report what the build computed.
#
# Arguments: what the value is, what the build computed, what the program reports.
require() {
    if [[ "$2" == "$3" ]]; then
        return
    fi
    {
        echo "${0##*/}: ${program}: the $1 stamp did not bind."
        echo "  build computed: $2"
        echo "  binary reports: $3"
        echo "  The -X paths in the Makefile's LDFLAGS name symbols that do not exist."
    } >&2
    exit 1
}

require version "${version}" "$("${program}" version --short --output value)"

# A release without its channel would refuse every plain `self upgrade`.
if [[ -n "${channel}" ]]; then
    require channel "${channel} ${prerelease}" \
        "$("${program}" version --output 'template={{.channel}} {{.prerelease}}')"
fi
