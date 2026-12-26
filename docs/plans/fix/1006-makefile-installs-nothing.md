---
title: "The Makefile installs no tools, and runs commands"
issue: https://github.com/NobleFactor/devlore-cli/issues/1006
status: complete
created: 2026-12-25
updated: 2026-12-25
documents:
  - kind: Manual
    path: docs/devlore-cli.1
  - kind: Guide
    path: docs/guides/provider-development.md
  - kind: Design
    path: docs/architecture/3-operation-namespaces.md
  - kind: Related work
    url: https://github.com/NobleFactor/devlore-cli/issues/1019
    text: "Dependencies are updated every month (#1019)"
---

# Plan: the Makefile installs no tools, and runs commands

Two pull requests carry out this plan. The first, [#1282](https://github.com/NobleFactor/devlore-cli/pull/1282), rewrote the Makefile, and broke how it generates code. The second [repairs that](#the-repair). It also shows every target in `make help`, and keeps the manual in step with the Makefile. Together they take the Makefile from 1,028 lines to 449.

## Issue 1006

`make complexity` installed `gocyclo` in the folder that `GOBIN` names, and looked for it in another. The Owner decided on 2026-12-25 that the Makefile installs no tools, that its recipes run commands without a shell program around them, and that whatever nothing uses goes.

<a id="the-tools"></a>

## 1. The tools

| Change | What changes | Why |
| --- | --- | --- |
| 1 | Nothing installs a tool, or says how to install one. Each tool runs by its name, from `PATH`, and the Makefile names the version it expects when one is missing | The Makefile looked for `gocyclo` where Go hadn't put it |
| 2 | `make complexity` is one command | When `gocyclo` crashed, the check passed |
| 3 | CI installs `gocyclo`, at the version that the Makefile names, and puts `golangci-lint` in the folder that `GOBIN` names | CI's machine starts without them |
| 4 | There is no target `psscriptanalyzer-pinned` | `make powershell-lint` loads the analyzer by its version, and PowerShell stops when it isn't there |

The issue proposed a `tool` directive in `go.mod` for `gocyclo`. That isn't needed when the machine has the tool. Every lint tool has a pin: `golangci-lint` and `gocyclo` in the Makefile, `scc` in CI's workflow, and the others in noblefactor-engprod's `Install-CITools.sh`, since [noblefactor-engprod#712](https://github.com/NobleFactor/noblefactor-engprod/issues/712).

<a id="the-tests"></a>

## 2. The tests

| Change | What changes | Why |
| --- | --- | --- |
| 5 | `make test`, `make test-race` and `make cover` run every package | All three left out `pkg/op/provider`, whose three tests pass |
| 6 | `make test` takes no result from Go's cache | Some tests build a program and run it, and the cache can't see that the program changed |
| 7 | `make test-scenario` runs every test of its two packages | It named each scenario by hand, and a test of 260 lines guarded the list |

<a id="the-rest"></a>

## 3. The rest

| Change | What changes | Why |
| --- | --- | --- |
| 8 | One rule generates every provider's code, every time | There were 30 rules, and a list of the 30. They went by the age of files, which doesn't say whether the code is right |
| 9 | There is no target `regenerate` | `make generate` does what it did |
| 10 | The gate compares only generated files with git, and asks `go mod tidy -diff` about `go.mod` | It failed on any edit that wasn't staged |
| 11 | The checks use this tree's own star, even when there is a saved one. Whenever make uses another star, it says so | `build/star.lkg` took star's place whenever the file existed, without a word, so the checks could pass on code that another star had generated |
| 12 | `make dist` makes the checksums after the archives, and `make check` tests after the gate, under `-j` too | Nothing said that one comes after the other |
| 13 | The Makefile has no `verify-ldflags` and no `build-all`, and it drops two tools and nine variables. `make docs` generates the reference once | Nothing uses them. `verify-ldflags` checked the settings of GoReleaser, which nothing runs |
| 14 | A comment says why, and not what happened when | The Makefile had 383 lines of comments, and has 79 |
| 15 | The manual, `docs/devlore-cli.1`, is in `mdoc`, and has every target and variable | It left out 7 targets and 3 variables |

<a id="the-repair"></a>

## 4. The repair

<a id="code-generation"></a>

### 4.1 Code generation

In #1282, one file stood for all that star writes for a provider, and its age decided whether star ran. That made the first of these cases worse, and broke the second and the third:

| Case | What happens | Before #1282 | After it | Repaired |
| --- | --- | --- | --- | --- |
| 1 | Someone deletes each of the 159 files that star writes for the providers, in turn | make misses 44 | make misses 129 | make misses none |
| 2 | star stops halfway, and make runs again | It stops again | It ends with 0, as if the code were complete | It stops again |
| 3 | star doesn't build, and there is another one that works | `make generate` and `make regenerate` can use it | `make regenerate` ignores it, and fails | `make generate` can use it |
| 4 | Each of 80 sources changes in turn | make misses 38 | make misses none | make misses none |
| 5 | A template of star's changes | Only `make regenerate` uses the change | Only `make regenerate` uses the change | `make generate` uses the change |
| 6 | There is a new provider | It needs its own rule in the Makefile | It needs nothing | It needs nothing |

The repair has one plain rule: star generates every provider's code, every time. So an ordinary make doesn't skip a provider that hasn't changed, which [#572](https://github.com/NobleFactor/devlore-cli/issues/572) asked for and [#702](https://github.com/NobleFactor/devlore-cli/issues/702) kept. make could tell only by the age of files, which is why it missed files in the first and the fourth case. The rule adds about three seconds to an ordinary make. The repair also does this:

1. It brings `make star-lkg` back, which #1282 removed. [Action namespaces](../../architecture/3-operation-namespaces.md#step-2--make-generate) and [the projected provider API](../../architecture/3.2-projected-provider-api.md#consumers) both pin code generation to a last known good star, so that a broken tree can't strand the generated files. No design changes.
2. A build on Windows uses the committed code, and says so, because star isn't reliable there. The quality gate, on Linux, proves that the committed code is what star generates.
3. While it generates code, star leaves out the commands of the user's own. On a Mac that has the organization's commands, `make generate` takes 4 seconds without them, and 22 with them.
4. When an action and another part of a provider's package have the same name, star gives that name. Before, it failed on the text of that message.
5. When a provider's method takes a `context.Context` first, star says that the method has to take the activation record, which has the context. `pkg/op` fills in that record, and nothing else.
6. The Makefile finds a package that has only a resource by its `resource.go`. It named `mem`, the only one, by hand, so it would have left out the next one without a word.

<a id="help-and-manual"></a>

### 4.2 Help, the manual and the guide

1. Every target that someone runs has a help comment. `make help` left out `all`, `print-VARIABLE`, and the target that generates the code of one provider.
2. There is no `HELP_COLWIDTH`, because nothing sets the width of the help's first column.
3. The manual has the headings of `make help`, and make's exit statuses.
4. A test, `cmd/devlore-docs/manual_test.go`, fails when a target has no help comment, when the Makefile and the manual differ in a target, its heading or a variable, and when `mandoc` has a warning. CI runs it on every platform, and has `mandoc` on macOS.
5. The guide to writing a provider no longer asks for a rule in the Makefile, and it has the directives that star reads. Since [#726](https://github.com/NobleFactor/devlore-cli/pull/726), it had asked for two values that star refuses and five directives that star ignores.

<a id="version-stamp"></a>

### 4.3 The version stamp

A build ends by asking `writ` for its version, to prove that the stamps are in the programs. It asked this machine's own among the products, which an earlier build can have left there. So after a commit, `make build PLATFORM=windows/amd64` failed on a good build. It asks `build/writ`, which every build makes for this machine.

<a id="checks"></a>

## 5. Checks

<a id="checks-of-the-first"></a>

### 5.1 The first pull request

1. `make check`, `make test-race` and `make test-scenario` pass on macOS, with the tools that it has.
2. In a clone, each of these fails, as it should: `complexity` without `gocyclo` and with one that crashes; `golangci-lint-pinned` without `golangci-lint` and with another version; `powershell-lint` without a base layer and without its analyzer; the gate with a line in `go.mod` that nothing needs, and with stale generated code in git. An edit that isn't staged passes.
3. The one rule covers the same 30 providers as the old ones, and runs only for the provider whose source changed.
4. `make -j8 dist` writes checksums that match.
5. CI runs the gate on Linux, and the tests and scenarios on all five platforms.

<a id="checks-of-the-repair"></a>

### 5.2 The repair

1. `make check` passes on macOS, with a saved star in place that always fails, so no check uses it. `make test-race` and `make test-scenario` pass there too.
2. Each case of [the table](#code-generation) ran in copies of develop, with all three Makefiles.
3. When someone really deletes each of the 159 files, `make generate` brings 146 back. For the other 13 it stops with an error, because star needs them to build or start. With a saved star, all of them come back, even after someone deletes them all at once.
4. These pass too: all the generated files spoiled, the installed star named with `STAR`, `-j8`, a folder with a space in its name, and `GOOS=windows` on a Mac. Stale code in a commit fails the gate's comparison.
5. With an extra method in 29 providers, all three Makefiles give the same code, byte for byte.
6. Every target that neither CI nor `make check` runs works in a copy of develop.
7. The test of the manual fails, as it should, for eight ways of breaking the step between the Makefile and the manual.
8. These checks prove nothing about star on Windows. No build, test or scenario there generates code.

One generated file, flow's `module.gen_test.go`, never comes back, because star stopped writing it in [#697](https://github.com/NobleFactor/devlore-cli/pull/697). The repair leaves it alone.
