---
title: "The installers and self upgrade: roadmap"
type: Roadmap
status: Draft
created: 2026-12-24
updated: 2026-12-24
owner: "NobleFactor/devlore"
issue: https://github.com/NobleFactor/devlore-cli/issues/949
---

# The installers and self upgrade: roadmap

[Schedule](https://github.com/orgs/NobleFactor/projects/29/views/2?filterQuery=schedule%3A%22the+install+scripts+tell+the+truth%2C+upgrade+fetches%2C+and+Windows+has+an+installer%22) · [Schedule issue](https://github.com/NobleFactor/devlore-cli/issues/949)

This schedule began on 2026-09-24, before a schedule needed a roadmap. Its steps supply this one, written on 2026-12-24. Section 2 is history, and section 3 is what's left.

## 1. Outcome

**Before:** Nobody had published `install.ps1`, and it needed a PowerShell that a fresh Windows machine doesn't have. The site that serves the installers didn't build, neither installer registered a layer, and a machine could move to a newer build only with a clone.

**After:** One command on a fresh macOS, Linux or Windows machine installs `lore`, `star` and `writ`, and registers the layers it's given. The site serves both installers to anybody. `self upgrade` fetches the newest build, checks it and installs it.

## 2. What shipped

| # | Result | Steps | When |
| --- | --- | --- | --- |
| 1 | One command installs on a fresh machine, Windows PowerShell 5.1 included, and registers the layers it's given | [#948](https://github.com/NobleFactor/devlore-cli/issues/948), [#950](https://github.com/NobleFactor/devlore-cli/issues/950), [#958](https://github.com/NobleFactor/devlore-cli/issues/958), [#965](https://github.com/NobleFactor/devlore-cli/issues/965), [#982](https://github.com/NobleFactor/devlore-cli/issues/982), [#1029](https://github.com/NobleFactor/devlore-cli/issues/1029), [#1104](https://github.com/NobleFactor/devlore-cli/issues/1104) | September 25 to October 22 |
| 2 | The installers refuse an archive they can't verify, say what they did, and have a test for each promise | [#1002](https://github.com/NobleFactor/devlore-cli/issues/1002), [#1044](https://github.com/NobleFactor/devlore-cli/issues/1044), [#1050](https://github.com/NobleFactor/devlore-cli/issues/1050), [#1051](https://github.com/NobleFactor/devlore-cli/issues/1051), [#1052](https://github.com/NobleFactor/devlore-cli/issues/1052), [#1109](https://github.com/NobleFactor/devlore-cli/issues/1109), [#1161](https://github.com/NobleFactor/devlore-cli/issues/1161) | October 4 to November 7 |
| 3 | The site builds, and serves both installers and every program's reference | [#952](https://github.com/NobleFactor/devlore-cli/issues/952), [#956](https://github.com/NobleFactor/devlore-cli/issues/956), [devlore.noblefactor.com#455](https://github.com/NobleFactor/devlore.noblefactor.com/issues/455), [devlore.noblefactor.com#457](https://github.com/NobleFactor/devlore.noblefactor.com/issues/457), [devlore.noblefactor.com#459](https://github.com/NobleFactor/devlore.noblefactor.com/issues/459) | September 26 |
| 4 | `self upgrade` fetches a newer build, and `self install` and `uninstall` keep and remove the right files | [#947](https://github.com/NobleFactor/devlore-cli/issues/947), [#1003](https://github.com/NobleFactor/devlore-cli/issues/1003), [#1005](https://github.com/NobleFactor/devlore-cli/issues/1005), [#1045](https://github.com/NobleFactor/devlore-cli/issues/1045), [#1047](https://github.com/NobleFactor/devlore-cli/issues/1047), [#1048](https://github.com/NobleFactor/devlore-cli/issues/1048), [#1049](https://github.com/NobleFactor/devlore-cli/issues/1049) | October 1 to 21 |
| 5 | `writ` knows which Linux it runs on, matches platforms by the same rules as `lore`, and its templates end in `.tmpl` | [#959](https://github.com/NobleFactor/devlore-cli/issues/959), [#944](https://github.com/NobleFactor/devlore-cli/issues/944), [#974](https://github.com/NobleFactor/devlore-cli/issues/974) | September 29 and 30 |
| 6 | `writ` says when it can't read a layer, a second run recovers from a stopped one, and a secret deploys as itself | [#1059](https://github.com/NobleFactor/devlore-cli/issues/1059), [#983](https://github.com/NobleFactor/devlore-cli/issues/983), [#977](https://github.com/NobleFactor/devlore-cli/issues/977) | October 21 to 24 |
| 7 | A release says where its parts are, and running it again gives the same release | [#962](https://github.com/NobleFactor/devlore-cli/issues/962), [#980](https://github.com/NobleFactor/devlore-cli/issues/980), [#1034](https://github.com/NobleFactor/devlore-cli/issues/1034) | September 29 to October 24 |
| 8 | The guides, the README and the release page say what's there | [#946](https://github.com/NobleFactor/devlore-cli/issues/946), [#1055](https://github.com/NobleFactor/devlore-cli/issues/1055), [#1056](https://github.com/NobleFactor/devlore-cli/issues/1056), [#1060](https://github.com/NobleFactor/devlore-cli/issues/1060) | September 30 to October 21 |
| 9 | Two `star` commands take their flags and their repositories from where a user expects | [#1053](https://github.com/NobleFactor/devlore-cli/issues/1053), [noblefactor-engprod#253](https://github.com/NobleFactor/noblefactor-engprod/issues/253) | October 20 and 21 |
| 10 | Six steps in a private repository | Not named here | September 26 to October 1 |

## 3. What remains

| # | Result | Steps |
| --- | --- | --- |
| 1 | `--dry-run` changes nothing in the `self` commands, and their flags come from the configuration system | [#1004](https://github.com/NobleFactor/devlore-cli/issues/1004), [#1054](https://github.com/NobleFactor/devlore-cli/issues/1054) |
| 2 | The site serves the current installers, and nobody has to sign in for `install.ps1` | [devlore.noblefactor.com#504](https://github.com/NobleFactor/devlore.noblefactor.com/issues/504) |

## 4. When it ends

The [Schedule issue](https://github.com/NobleFactor/devlore-cli/issues/949) has the deliverable. This roadmap agrees with what the schedule delivered when it closes.
