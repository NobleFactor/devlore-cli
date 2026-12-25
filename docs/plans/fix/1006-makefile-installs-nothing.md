---
title: "The Makefile installs no tools"
issue: https://github.com/NobleFactor/devlore-cli/issues/1006
status: complete
created: 2026-12-25
updated: 2026-12-25
documents:
  - kind: Related work
    url: https://github.com/NobleFactor/devlore-cli/issues/1019
    text: "Dependencies are updated every month (#1019)"
---

# Plan: the Makefile installs no tools

`make complexity` installed gocyclo in the folder that `GOBIN` names, and looked for it in another. The Owner decided on 2026-12-25 that the Makefile installs no tools, and looks for Go programs only where `GOBIN` says. One pull request does that, and closes the issue.

## Issue 1006

| # | What changes | Why |
| --- | --- | --- |
| 1 | `make complexity` is one command: the gocyclo in the folder that `GOBIN` names, without the tests | The shell around it hid a failure. When gocyclo crashed, the check passed |
| 2 | The Makefile no longer says how to install golangci-lint, PSScriptAnalyzer, make or Git for Windows | It installs no tools. The checks of golangci-lint's and PSScriptAnalyzer's versions stay |
| 3 | `psscriptanalyzer-pinned` is gone | `make powershell-lint` loads the analyzer by its version, and PowerShell stops when that version isn't there |
| 4 | `.github/workflows/ci.yaml` installs gocyclo 0.6.0, and puts golangci-lint in the folder that `GOBIN` names | CI's machine starts without them |
| 5 | `make test`, `make test-race` and `make cover` run every package | All three left out `pkg/op/provider`, whose three tests pass |
| 6 | `make test` takes no result from Go's cache | Some tests build a program and run it, and the cache can't see that the program changed |

The issue proposed a `tool` directive in `go.mod` for gocyclo, and to pin shellcheck and shfmt here. The directive isn't needed, since the tool is where `GOBIN` says. noblefactor-engprod's `Install-CITools.sh` has pinned the other two since noblefactor-engprod#712, and CI installs them from there.

## Checks

1. `make check` passes on macOS with golangci-lint 2.16.0.
2. With a gocyclo that crashes, `make complexity` fails. The old one passed.
3. `make powershell-lint` fails without a base layer, and with an analyzer version that isn't there. `make golangci-lint-pinned` fails with golangci-lint 2.14.0.
4. CI runs the gate on Linux, and the tests and scenarios on all five platforms.
