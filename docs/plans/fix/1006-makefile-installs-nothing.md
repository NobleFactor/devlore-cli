---
title: "The Makefile installs no tools, and runs commands"
issue: https://github.com/NobleFactor/devlore-cli/issues/1006
status: active
created: 2026-12-25
updated: 2026-12-26
documents:
  - kind: Manual
    path: docs/devlore-cli.1
  - kind: Guide
    path: docs/guides/provider-development.md
  - kind: Guide
    path: wiki/Releasing.md
  - kind: Design
    path: docs/architecture/3-operation-namespaces.md
  - kind: Status record
    path: docs/architecture/3-operation-namespaces.status.md
  - kind: Reference
    path: docs/package-reference.md
  - kind: Related work
    url: https://github.com/NobleFactor/devlore-cli/issues/1019
    text: "Dependencies are updated every month (#1019)"
---

# Plan: the Makefile installs no tools, and runs commands

Two pull requests carry out this plan. The first, [#1282](https://github.com/NobleFactor/devlore-cli/pull/1282), rewrote the Makefile, and broke how it generates code. The second [repairs that](#the-repair). It also shows every target in `make help`, and keeps the manual in step with the Makefile. Together they take the Makefile from 1,028 lines to 475, and move two programs out of its recipes. [Section 6](#milestones) says what the plan still needs.

## Issue 1006

`make complexity` installed `gocyclo` in the folder that `GOBIN` names, and looked for it in another. The Owner decided on 2026-12-25 that the Makefile installs no tools, that its recipes run commands without a shell program around them, and that whatever nothing uses goes.

<a id="the-tools"></a>

## 1. The tools

| Change | What changes | Why |
| --- | --- | --- |
| 1 | Nothing installs a tool, or says how to install one. Each tool runs by its name, from `PATH`, and the Makefile names the version it expects when one is missing | The Makefile looked for `gocyclo` where Go hadn't put it |
| 2 | `make complexity` runs one command, once it knows that `gocyclo` has the right version | When `gocyclo` crashed, the check passed |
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
| 8 | One rule covers the code of every provider | There were 30 rules, and a list of the 30, and each new provider needed one more |
| 9 | There is no target `regenerate` | The quality gate generates all the code, with `make --always-make generate` |
| 10 | The gate compares only generated files with git, and asks `go mod tidy -diff` about `go.mod` | It failed on any edit that wasn't staged |
| 11 | The checks use this tree's own star, even when there is a saved one. Whenever make uses another star, it says so | `build/star.lkg` took star's place whenever the file existed, without a word, so the checks could pass on code that another star had generated |
| 12 | `make dist` makes the checksums after the archives, and `make check` tests after the gate, under `-j` too | Nothing said that one comes after the other |
| 13 | The Makefile has no `verify-ldflags` and no `build-all`, and it drops two tools and nine variables. `make docs` generates the reference once | Nothing uses them. `verify-ldflags` checked the settings of GoReleaser, which nothing runs |
| 14 | A comment says why, and not what happened when | The Makefile had 383 lines of comments, and has 103 |
| 15 | The manual, `docs/devlore-cli.1`, is in `mdoc`, and has every target and variable | It left out 7 targets and 3 variables |
| 16 | What takes a program of its own is a [script](#scripts) | Two recipes held one |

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

After star has written all files of a provider, make records that in `build/generated`, with a list of the files in other packages that star read for it. star runs for a provider when one of these is newer than its record:

- A Go file of the provider, but not a test by hand. star's own output is among those.
- A Go file of another package in this module that star read for it, except the constants for the names of its actions. star reads the packages that the provider imports, directly or through others. It also reads one that only a single system needs, when the provider has a file for that system alone, or when a name means something else there.
- A folder of the provider, because its time changes when it loses a file.
- A file of star's generator, which includes the engine's rule for names, `pkg/op/helpers.go`.
- The module's own file, `go.mod`.

It also runs for a provider when one of those packages has gained or lost a file. It runs for every provider when the generator has, or when another star generated the code last. So a second build generates nothing, as [#572](https://github.com/NobleFactor/devlore-cli/issues/572) asked for and [#702](https://github.com/NobleFactor/devlore-cli/issues/702) kept.

All providers import `pkg/op`, which needs ten other packages of this module on every system. So after a change in one of these, make generates the code of all 30. On a Mac, that takes 17 seconds, and 5 with `make --jobs=8 generate`. In #1282, such a change generated nothing. star looked only at the letters of a type there, so its code depended on no other package.

Ages alone prove nothing. So the quality gate generates all the code, whatever its age. Then it compares the generated files with git, and fails when one differs, or when git doesn't have it. A file that git ignores counts too.

The repair also does this:

1. It brings `make star-lkg` back, which #1282 removed. [Action namespaces](../../architecture/3-operation-namespaces.md#step-2--make-generate) and [the projected provider API](../../architecture/3.2-projected-provider-api.md#consumers) both pin code generation to a last known good star, so that a broken tree can't strand the generated files.
2. A star that someone names with `STAR` does all the work of that make, lint included. Its path can have a space in it.
3. The only files that star replaces or deletes are its own, which it knows by the comment before the `package` line. An empty file with a name that star uses counts as one, too. When a provider no longer needs one, star deletes it. That includes flow's `module.gen_test.go`, which star stopped writing in [#697](https://github.com/NobleFactor/devlore-cli/pull/697). When another file has a name that star needs, star says so, and changes nothing. star looks at each file again right before it replaces or deletes it, and leaves one alone that another program has written in the meantime.
4. An interrupted run of star can leave an empty file. It stops the inventory's program, and star isn't built without the inventory. So `make generate` deletes an empty file with a name of star's, and star writes it again when the provider needs it. make leaves the file alone when something else has filled it in the meantime.
5. When a package has neither a provider nor a resource any more, star deletes all of its files there. make finds such a package by the files that star generated. The inventory leaves out what star generated for it. What a person or another generator wrote there still counts.
6. No method asks its caller for a `context.Context`, or for another type with the methods of one. The same goes for a pointer, a list, a map or a channel of such a type, and for a type that embeds one or has one as a type argument. star refuses such a parameter, whatever name its type has, and whichever package declares it. The same holds for the methods of a resource, and of each type that one of these methods returns. A method takes the activation record instead, which has the context, and which `pkg/op` fills in.
7. Go itself says which files belong to a package on each system that the programs run on, and what each name in them means. star asks the `go` command for the settings of a system and for the packages that a file imports, and Go's type checker for the types. An imported package can have files for one system alone, too. So star reads the provider's package again for each system where a name means something else. Before, star read every file in the folder and in the folders below, and compared the letters of a name. star's provider `goast` gains four functions for this: `builds`, `mistakes`, `compiles_everywhere` and `generated_mark`. So a tool with `//go:build ignore`, a comment, parentheses, an alias or a package in a folder below changes nothing.
8. At a syntax error, and at a mistake in a declaration, star names the place, and changes nothing. Its own output doesn't count, because star writes that again. Before, it left a file with a syntax error out, and generated the code of the rest.
9. Before star writes anything, Go's type checker reads the generated code with the declarations of the package and of what it imports, as they're on each system. When the generated code has a mistake, star names the place, and changes nothing. So it finds a constructor that doesn't return a resource, a provider without its `NewProvider`, and an action with the name of something else in the package. The build finds a mistake in the body of a function or in the value of a variable.
10. Whatever name a file gives the types of `pkg/op`, star knows them. It looked for the letters `op.ProviderBase`, so it refused a provider that imports the package by another name.
11. Go says which names it exports, in every alphabet, and the engine's own function makes each name for a script. star had rules of its own for both. So it left out a method such as `Öffne`, and its name for `Read2Files` wasn't the engine's. It also left out a method whose name ends with `Planned`, even when there was no method that it belongs to.
12. The inventory's program lists a package when its own code can call a function that announces as a program starts. It takes the meaning of a name from Go's type checker. The call of a method leads to that method alone. When a value gets into an interface or to another package, or its type depends on another package, each method of its type counts, because the program reads only the code of the package at hand. Before, it looked for the letters `op.AnnounceProvider`. So it left out a package that imports `pkg/op` by another name, without a word, and took one that only mentions the function.
13. The same program reads every file that Go compiles before it lists anything, and stops at a syntax error. Before, such an error hid the package without a word.
14. For each of these, star stops and says why: an announcement that would differ between systems; an alias in the place of a provider or a resource; a resource, a planner or a method with type parameters; a type without a name that Go exports; and a type whose file another type needs or Go would leave out. Before, it wrote code that didn't build or start, or left the type out without a word.
15. A resource has the constructor that the generated code calls, `Discover<Type>`. star took a function `New<Type>` for one as well, and then its code didn't build. The struct behind a resource has the same name with a small first letter. star reads the resource's methods there, and stops when no type has that name. Before, it left the methods out without a word.
16. A type that a resource's method returns gets its announcement, too. Before, star looked only at what the methods of a provider return. So in a package without a provider, it announced nothing but the resources.
17. The generated code follows [the Go standard](https://github.com/NobleFactor/noblefactor-engprod/blob/develop/docs/standards/coding/go.md), which has no exception for it. It broke the standard 519 times in 160 files, for example without a blank line after a function's signature. So the generated files of all 30 providers change here, in their comments, blank lines and line breaks, and in the names of three tests.
18. One of the tests that star generates asks a provider for a method that isn't there. It asked for `nonexistent_method`, so it failed for a provider with a method `NonexistentMethod`. It asks for a name with blanks, which Go gives to no method. That changes three lines in the tests of 28 providers.
19. While it generates code, star leaves out the commands of the user's own. That saves as much time as the questions to Go cost. On a Mac that has the organization's commands, all 30 providers take 17 seconds, and took 17 before. With those commands, they take 31.
20. The Makefile finds a package that has only a resource by its `resource.go`. It named `mem`, the only one, by hand, so it would have left out the next one without a word.
21. Asked for the code of a folder that star can't generate code for, make says why. This covers `elevator`, and any folder that has neither a provider nor a resource, whatever another generator wrote there.
22. A build on Windows uses the committed code, and says so, because star isn't reliable there. The quality gate, on Linux, proves that the committed code is what star generates.
23. `make checksums` lists only the archives. Run twice, it listed the file of its first run.
24. The inventory's files say which program writes them, `devlore-inventory`. They named one that doesn't exist.
25. A dry run, `make -n`, changes nothing. Under `.ONESHELL`, make runs a whole recipe in a dry run when one line of it calls make, so a preview of `make dist-all` replaced the archives. A recipe that calls make does nothing else. A test asks make for its recipes to check that, and tries a dry run of `make dist`.

<a id="help-and-manual"></a>

### 4.2 Help, the manual and the documents

1. Every target that someone runs has a help comment. `make help` left out `all`, `print-VARIABLE`, and the target that generates the code of one provider. It also shows each target of a rule that has several.
2. There is no `HELP_COLWIDTH`. The first column of the help is as wide as its longest name.
3. The manual has the headings of `make help`, and make's exit statuses.
4. A test, `cmd/devlore-docs/manual_test.go`, runs `make help`. It fails when a target isn't there, when the Makefile and the manual differ in a target, its heading or a variable, and when `mandoc` has a warning. CI runs it with the tests on five platforms, and has `mandoc` on macOS.
5. The guide to writing a provider no longer asks for a rule in the Makefile. It has the directives that star reads, and says which methods star announces. Since [#726](https://github.com/NobleFactor/devlore-cli/pull/726), it had asked for two values that star refuses and five directives that star ignores.
6. The design of action namespaces has the files, the surfaces and the rules for methods that star has. It states its goals, and follows arc42.
7. The page about releases says where the version of a build comes from. It named a default that doesn't exist.
8. The page that lists the packages has every one. It named two folders that don't exist, and left packages out.

<a id="version-stamp"></a>

### 4.3 The version stamp

A build ends by asking `writ` for its version, to prove that the stamps are in the programs. It asked this machine's own among the products, which an earlier build can have left there. So after a commit, `make build PLATFORM=windows/amd64` failed on a good build. It asks `build/writ`, which every build makes for this machine. The build also stops when `writ` gives the right answer and then ends with an error, and so do the checks of the versions of `golangci-lint` and `gocyclo`.

<a id="scripts"></a>

### 4.4 The scripts

These programs were in recipes, and are in `scripts/`:

| Script | What it does | Target |
| --- | --- | --- |
| `Show-MakeHelp.awk` | Prints the help | `help-short` |
| `Build-Distribution.sh` | Builds the archives of a release | `dist-all` |

`Build-Distribution.sh` has copies of the functions that it uses from the organization's Bash helper, made by hand. [The plan of #1037](../chore/1037-install-sh-embeds-declare.md) settled that for `install.sh` and two other scripts. The job that builds a release doesn't fetch the helper, which also needs bash 5.3, and macOS ships 3.2.

<a id="checks"></a>

## 5. Checks

<a id="checks-of-the-first"></a>

### 5.1 The first pull request

1. `make check`, `make test-race` and `make test-scenario` pass on macOS, with the tools that it has.
2. In a clone, each of these fails, as it should: `complexity` without `gocyclo` and with one that crashes; `golangci-lint-pinned` without `golangci-lint` and with another version; `powershell-lint` without a base layer and without its analyzer; the gate with a line in `go.mod` that nothing needs, and with stale generated code in git. An edit that isn't staged passes.
3. The one rule covers the same 30 providers as the old ones, and runs only for the provider whose source changed.
4. `make -j8 dist` writes checksums that match.
5. CI runs the gate on Linux, the tests on five platforms, and the scenarios on six.

<a id="checks-of-the-repair"></a>

### 5.2 The repair

1. `make check` passes on macOS, with a saved star in place that always fails, so no check uses it. `make test-race` and `make test-scenario` pass there too.
2. The gate passes with another star, too. That one generates the code of all 30 providers and runs star's three lint checks, and nothing runs this tree's own, which always fails there.
3. The first build generates the code of 30 providers, and the second and the third of none. `make --dry-run --what-if` shows what an edit to a file brings. For each of 714 Go files, make names exactly the providers whose code can depend on it. Those have the file or import its package, as the `go` command finds them. No code depends on a test by hand, and no importer's on the names of a provider's actions. So make names none for 281 files, one for 265, and more for 168. For `go.mod` and each of the generator's 26 files, it names all 30. Real edits agree with that. So do files that come, go or get another name in an imported package, and a file that the generator has lost.
4. Each case of [the table](#code-generation) ran in copies of develop, with all three Makefiles.
5. When someone really deletes each of the 159 files, `make generate` brings 146 back. For the other 13 it stops with an error, because star needs them to build or start. With a saved star, all of them come back, even after someone deletes them all at once.
6. These pass too: all the generated files spoiled, `-j8`, a folder with a space in its name, a star with one in its path, and `GOOS=windows` on a Mac. Several targets at once, such as `make -j8 star generate`, build star once. A build and a release pass with the bash, `awk` and `sed` that macOS ships, and without a `diff`, which Fedora's and Rocky Linux's containers lack.
7. A star from before the repair can't generate the code. It names the function that it lacks, and changes no file.
8. The gate's comparison fails for stale code in a commit, for a generated file that git doesn't have, and for one that git ignores.
9. With an extra method in 29 providers, this Makefile gives the same code in 155 files as the one of #1282: the same declarations, word for word, but for the names of three tests, and for the name that 28 of them ask for in vain. Seven more files differ on purpose: both inventories name another program, flow has no `module.gen_test.go`, and the four files of star's provider `goast` cover its four added functions.
10. The archives of all six platforms have the same bytes with the Makefile of #1282 and with this one.
11. Every target that neither CI nor `make check` runs works in a copy of develop. A dry run of each target changes no file: in a fresh checkout, after star has generated the code, and after the generator has changed.
12. With one fault at a time put back, the tests fail, as they should. That covers 17 faults in the Makefile, its help and its manual, and 229 in star's generator, its readers of Go code and the inventories' program.
13. When all 62 files that import `pkg/op` for the providers give it another name, star generates the same code.
14. When `writ`, `golangci-lint` or `gocyclo` has the right version and its query ends with an error, the check of that version fails.
15. For 75 small packages that are unusual and right, star generates the code. Go compiles it for three systems, the tests that star generated pass, and a program with each package starts. star refuses 73 others, each with one mistake in it, and changes none of their files.
16. Of 12,583 small packages, 12,542 announce themselves when a program that has them all starts. The inventories' program lists each of these. It lists two more: one whose call stands behind a condition, and one with a key that code only looks up.
17. When another target or another program fills an empty file while make or star runs, both leave that file alone.
18. Some rules are for the engine alone to check, when a program starts. For seven packages that each break one of them, star generates the code, and the tests that it generated fail with the reason.
19. Windows has less proof. The tests of star's generator pass there, on small samples. No build or scenario there generates code.

<a id="milestones"></a>

## 6. Completion milestones

| Milestone | Required? | Expected evidence | State and result |
| --- | --- | --- | --- |
| Implementation | Yes | Both pull requests together hold what sections 1 to 4 say, and the repair has passed its review and its audit | The part of #1282 is on develop. The repair needs its review and its audit |
| Merge | Yes | Both pull requests are on develop | #1282 merged on 2026-12-25. The repair is open |
| Deployment | No. Every checkout has the Makefile, and nothing installs it | None | None |
| Verification | Yes | CI passes on develop, and the release that it builds there has every archive | Pending |
