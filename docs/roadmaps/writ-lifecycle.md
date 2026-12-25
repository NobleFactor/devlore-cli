---
title: "Writ lifecycle management: roadmap"
type: Roadmap
status: Draft
created: 2026-12-24
updated: 2026-12-24
owner: "NobleFactor/devlore"
issue: https://github.com/NobleFactor/devlore-cli/issues/916
---

# Writ lifecycle management: roadmap

[Schedule](https://github.com/orgs/NobleFactor/projects/29/views/2?filterQuery=schedule%3A%22writ+lifecycle+management%3A+the+record%2C+its+lifetimes%2C+and+the+four+operations+over+it%22) · [Schedule issue](https://github.com/NobleFactor/devlore-cli/issues/916) · [Design](../architecture/5.1-reconciliation.md)

This schedule began on 2026-09-22, before a schedule needed a roadmap. Its steps supply this one, written on 2026-12-24. Section 2 is history, and section 3 is what's left.

## 1. Outcome

**Before:** The record of a deployment held every receipt that the machine had ever written, so a file that left its layer stayed in it for good. `reconcile` compared the machine with that record, and repaired nothing.

**After:** `deploy` replaces the record, `upgrade` updates it, `decommission` removes it, and `reconcile` restores the machine to it, on every platform.

## 2. What shipped

| # | Result | Steps | When |
| --- | --- | --- | --- |
| 1 | `deploy` replaces the record, and `reconcile`'s words say how the machine differs from it | [#922](https://github.com/NobleFactor/devlore-cli/issues/922), [#923](https://github.com/NobleFactor/devlore-cli/issues/923) | September 24, [#940](https://github.com/NobleFactor/devlore-cli/pull/940) |
| 2 | `adopt` says which platform a file is for, and leaves a record of the deployment | [#931](https://github.com/NobleFactor/devlore-cli/issues/931) | September 24, [#940](https://github.com/NobleFactor/devlore-cli/pull/940) |
| 3 | The layer journey's last check holds on Windows | [#941](https://github.com/NobleFactor/devlore-cli/issues/941) | September 24, [#943](https://github.com/NobleFactor/devlore-cli/pull/943) |

## 3. What remains

| # | Result | Steps |
| --- | --- | --- |
| 1 | The other three operations do to the record what their names say | [#924](https://github.com/NobleFactor/devlore-cli/issues/924), [#928](https://github.com/NobleFactor/devlore-cli/issues/928), [#929](https://github.com/NobleFactor/devlore-cli/issues/929) |
| 2 | A scope has one word, one flag and one prefix in the environment | [#925](https://github.com/NobleFactor/devlore-cli/issues/925), [#926](https://github.com/NobleFactor/devlore-cli/issues/926), [#927](https://github.com/NobleFactor/devlore-cli/issues/927), [#1024](https://github.com/NobleFactor/devlore-cli/issues/1024) |
| 3 | Each layer stays at a pinned commit, and links point into a snapshot of it | [#846](https://github.com/NobleFactor/devlore-cli/issues/846), [#971](https://github.com/NobleFactor/devlore-cli/issues/971), [#972](https://github.com/NobleFactor/devlore-cli/issues/972), [noblefactor-engprod#250](https://github.com/NobleFactor/noblefactor-engprod/issues/250) |
| 4 | People can list, check and prune old lifetimes | [#930](https://github.com/NobleFactor/devlore-cli/issues/930), [#1017](https://github.com/NobleFactor/devlore-cli/issues/1017) |
| 5 | `adopt` works before the first deployment, and for Windows' own files | [#1018](https://github.com/NobleFactor/devlore-cli/issues/1018), [#761](https://github.com/NobleFactor/devlore-cli/issues/761) |
| 6 | Every setting comes from the configuration system, and every documented setting has an effect | [#1009](https://github.com/NobleFactor/devlore-cli/issues/1009), [#1010](https://github.com/NobleFactor/devlore-cli/issues/1010), [#1011](https://github.com/NobleFactor/devlore-cli/issues/1011), [#1012](https://github.com/NobleFactor/devlore-cli/issues/1012), [#1013](https://github.com/NobleFactor/devlore-cli/issues/1013), [#1014](https://github.com/NobleFactor/devlore-cli/issues/1014), [#1015](https://github.com/NobleFactor/devlore-cli/issues/1015), [#1022](https://github.com/NobleFactor/devlore-cli/issues/1022), [#1025](https://github.com/NobleFactor/devlore-cli/issues/1025), [#1026](https://github.com/NobleFactor/devlore-cli/issues/1026), [#975](https://github.com/NobleFactor/devlore-cli/issues/975), [#683](https://github.com/NobleFactor/devlore-cli/issues/683) |
| 7 | Each root that a program works in has a name | [#597](https://github.com/NobleFactor/devlore-cli/issues/597), [#571](https://github.com/NobleFactor/devlore-cli/issues/571) |
| 8 | `self upgrade` takes the release channel unless somebody names another | [#1041](https://github.com/NobleFactor/devlore-cli/issues/1041) |
| 9 | Four steps in a private repository | Not named here |

## 4. When it ends

The [Schedule issue](https://github.com/NobleFactor/devlore-cli/issues/916) has the deliverable. This roadmap agrees with what the schedule delivered when it closes.
