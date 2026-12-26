# SPDX-License-Identifier: Apache-2.0
# Copyright Noble Factor. All rights reserved.
#
# Show-MakeHelp.awk - Prints one line for each target of a Makefile, under its headings.
#
# Usage: awk -f scripts/Show-MakeHelp.awk <makefile>...
#
# `make help` runs this, and a test compares what it prints with the manual. It takes two kinds of lines:
#
#   ##@ <heading>
#   <target>...: <prerequisite>... ## <what the targets do>
#
# A rule whose targets are in a variable doesn't show what to type, so its comment starts with that:
#
#   $(<variable>): <prerequisite>... ## <target>, <target>: <what the targets do>

/^##@ / {
    lines++
    heading[lines] = substr($0, 5)
}

/^[^#\t =][^#\t=]*:[^=].*## / {
    text = substr($0, index($0, "## ") + 3)
    targets = $0
    if (/^\$/) {
        targets = text
        sub(/^[^:]*: /, "", text)
    }
    sub(/:.*/, "", targets)

    count = split(targets, names, /[ ,]+/)
    for (i = 1; i <= count; i++) {
        if (names[i] == "") {
            continue
        }
        lines++
        target[lines] = names[i]
        purpose[lines] = text
        if (length(names[i]) > width) {
            width = length(names[i])
        }
    }
}

END {
    print "Usage: make <target> [VAR=VALUE]\n\nTargets:"
    for (i = 1; i <= lines; i++) {
        if (i in heading) {
            printf "\n%s\n", heading[i]
        } else {
            printf "  %-" width "s  %s\n", target[i], purpose[i]
        }
    }
    print "\nRun `make help-full` for the manual, including every VAR=VALUE."
}
