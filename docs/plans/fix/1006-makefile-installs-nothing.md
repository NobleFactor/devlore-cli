---
title: "The Makefile installs no tools, and runs commands"
issue: https://github.com/NobleFactor/devlore-cli/issues/1006
status: complete
created: 2026-12-25
updated: 2026-12-25
documents:
  - kind: Manual
    path: docs/devlore-cli.1
  - kind: Related work
    url: https://github.com/NobleFactor/devlore-cli/issues/1019
    text: "Dependencies are updated every month (#1019)"
---

# Plan: the Makefile installs no tools, and runs commands

`make complexity` installed gocyclo in the folder that `GOBIN` names, and looked for it in another. The Owner decided on 2026-12-25 that the Makefile installs no tools, that its recipes run commands without a shell program around them, and that whatever nothing uses goes. One pull request does that, and closes the issue. The Makefile goes from 1,028 lines to 437.

## Issue 1006

### The tools

| # | What changes | Why |
| --- | --- | --- |
| 1 | Nothing installs a tool, or says how to install one. Each tool runs by its name, from `PATH`, and the Makefile names the version it expects when one is missing | The Makefile looked for gocyclo where Go hadn't put it |
| 2 | `make complexity` is one command | When gocyclo crashed, the check passed |
| 3 | CI installs gocyclo, at the version that the Makefile names, and puts golangci-lint in the folder that `GOBIN` names | CI's machine starts without them |
| 4 | `psscriptanalyzer-pinned` is gone | `make powershell-lint` loads the analyzer by its version, and PowerShell stops when it isn't there |

### The tests

| # | What changes | Why |
| --- | --- | --- |
| 5 | `make test`, `make test-race` and `make cover` run every package | All three left out `pkg/op/provider`, whose three tests pass |
| 6 | `make test` takes no result from Go's cache | Some tests build a program and run it, and the cache can't see that the program changed |
| 7 | `make test-scenario` runs every test of its two packages | It named each scenario by hand, and a test of 260 lines guarded the list |

### The rest

| # | What changes | Why |
| --- | --- | --- |
| 8 | One rule generates every provider's code | There were 30, and a list of the 30. The new one also sees a change in any source of a provider, and not only in the files that a rule named |
| 9 | `make regenerate` runs star over every provider | It changed the time of each source, to make it look new |
| 10 | The gate compares only generated files with git, and asks `go mod tidy -diff` about `go.mod` | It failed on any edit that wasn't staged |
| 11 | An old star is used only when `STAR` names it | `build/star.lkg` took star's place whenever the file existed, without a word |
| 12 | `make dist` makes the checksums after the archives, and `make check` tests after the gate, under `-j` too | Nothing said that one comes after the other |
| 13 | `verify-ldflags`, `build-all`, `star-lkg`, two tools and four variables are gone, and `make docs` generates the reference once | Nothing used them. `verify-ldflags` checked the settings of GoReleaser, which nothing runs |
| 14 | A comment says why, and not what happened when | 383 of the lines were comments, and 71 are now |
| 15 | The manual, `docs/devlore-cli.1`, is in mdoc, and has every target and variable | It left out 7 targets and 3 variables |

The issue proposed a `tool` directive in `go.mod` for gocyclo. That isn't needed when the machine has the tool. Every lint tool has a pin: golangci-lint and gocyclo in the Makefile, scc in CI's workflow, and the others in noblefactor-engprod's `Install-CITools.sh`, since noblefactor-engprod#712.

## Checks

1. `make check`, `make test-race` and `make test-scenario` pass on macOS, with the tools that are installed there.
2. In a clone, each of these fails, as it should: `complexity` without gocyclo and with one that crashes; `golangci-lint-pinned` without golangci-lint and with another version; `powershell-lint` without a base layer and without its analyzer; the gate with a line in `go.mod` that nothing needs, and with stale generated code in git. An edit that isn't staged passes.
3. The one rule covers the same 30 providers as the old ones, and runs only for the provider whose source changed.
4. `make -j8 dist` writes checksums that match.
5. CI runs the gate on Linux, and the tests and scenarios on all five platforms.
