---
title: "The command line epic closes: roadmap"
type: Roadmap
status: Draft
created: 2026-12-24
updated: 2026-12-24
owner: "NobleFactor/devlore"
issue: https://github.com/NobleFactor/devlore-cli/issues/887
---

# The command line epic closes: roadmap

[Schedule](https://github.com/orgs/NobleFactor/projects/29/views/2?filterQuery=schedule%3A%22the+command+line+epic+closes%22) · [Schedule issue](https://github.com/NobleFactor/devlore-cli/issues/887) · [Epic](https://github.com/NobleFactor/devlore-cli/issues/740) · [Design](../architecture/10-command-line-interface.md)

This schedule began on 2026-09-12, before a schedule needed a roadmap. Its steps supply this one, written on 2026-12-24. Section 2 is history, and section 3 is what's left.

## 1. Outcome

**Before:** Fifteen of the epic's 23 tasks and bugs had closed, in no committed order. The documents, the constants and the programs each said something else about exit codes, and `--silent` let two lines through.

**After:** Every program in the suite follows one command-line convention, a test holds each rule, and the specification says what the code does.

## 2. What shipped

| # | Result | Steps | When |
| --- | --- | --- | --- |
| 1 | The shared root keeps the convention: `version` returns a result, `--silent` silences everything, a test finds every direct write to stdout, and the exit codes are the standard BSD ones | [#795](https://github.com/NobleFactor/devlore-cli/issues/795), [#794](https://github.com/NobleFactor/devlore-cli/issues/794), [#828](https://github.com/NobleFactor/devlore-cli/issues/828), [#884](https://github.com/NobleFactor/devlore-cli/issues/884) | September 14, [#890](https://github.com/NobleFactor/devlore-cli/pull/890) |
| 2 | A document prints as Markdown or as terminal text, the output formats have groups, and long output pages as it does in Git | [#826](https://github.com/NobleFactor/devlore-cli/issues/826), [#895](https://github.com/NobleFactor/devlore-cli/issues/895), [#830](https://github.com/NobleFactor/devlore-cli/issues/830) | September 18 |
| 3 | `writ repo set` and `unset` replace `add` and `remove`, a clone gets the name that Git would give it, and a group refuses a verb it doesn't have | [#897](https://github.com/NobleFactor/devlore-cli/issues/897), [#791](https://github.com/NobleFactor/devlore-cli/issues/791), [#792](https://github.com/NobleFactor/devlore-cli/issues/792), [#793](https://github.com/NobleFactor/devlore-cli/issues/793) | September 20, [#898](https://github.com/NobleFactor/devlore-cli/pull/898) |
| 4 | `file.mkdir` obeys `--conflict`, the conflict policy has the same names everywhere, and the `winget` driver finds what `winget` installed | [#822](https://github.com/NobleFactor/devlore-cli/issues/822), [#899](https://github.com/NobleFactor/devlore-cli/issues/899), [#900](https://github.com/NobleFactor/devlore-cli/issues/900) | September 21, [#901](https://github.com/NobleFactor/devlore-cli/pull/901) |
| 5 | Long help wraps, and every program has a generated reference | [#759](https://github.com/NobleFactor/devlore-cli/issues/759), [#787](https://github.com/NobleFactor/devlore-cli/issues/787) | September 21, [#902](https://github.com/NobleFactor/devlore-cli/pull/902) and [#905](https://github.com/NobleFactor/devlore-cli/pull/905) |
| 6 | The ledger hashes only what changed and claims only what the run made, and the design describes both the ledger and the catalog | [#904](https://github.com/NobleFactor/devlore-cli/issues/904), [#907](https://github.com/NobleFactor/devlore-cli/issues/907), [#906](https://github.com/NobleFactor/devlore-cli/issues/906) | September 22, [#911](https://github.com/NobleFactor/devlore-cli/pull/911) and [#912](https://github.com/NobleFactor/devlore-cli/pull/912) |
| 7 | What the last check before closing the schedule found missing. A test runs each program for its exit codes, its output flags and its narration. `lore search` gives an empty list when it finds nothing. Help fits a narrow terminal, and lists `man` too, which takes the name of a nested command. Golangci-lint refuses a direct write to stdout. Narration has no color under `NO_COLOR`. The specification says what the code does | The rest of [the audit's list](https://github.com/NobleFactor/devlore-cli/issues/740#issuecomment-5630028207) | The pull request that adds this row |

## 3. What remains

Nothing. The epic closed on September 23, and closing the schedule is the last act.

## 4. When it ends

The [Schedule issue](https://github.com/NobleFactor/devlore-cli/issues/887) has the deliverable. This roadmap agrees with what the schedule delivered when it closes.
