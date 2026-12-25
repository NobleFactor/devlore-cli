---
title: "Writ works on a machine that has never seen it: roadmap"
type: Roadmap
status: Draft
created: 2026-12-24
updated: 2026-12-24
owner: "NobleFactor/devlore"
issue: https://github.com/NobleFactor/devlore-cli/issues/894
---

# Writ works on a machine that has never seen it: roadmap

[Schedule](https://github.com/orgs/NobleFactor/projects/29/views/2?filterQuery=schedule%3A%22writ+works+on+a+machine+that+has+never+seen+it%22) · [Schedule issue](https://github.com/NobleFactor/devlore-cli/issues/894) · [Design](../architecture/10-command-line-interface.md)

This schedule began on 2026-09-14, before a schedule needed a roadmap. Its steps supply this one, written on 2026-12-24. Section 2 is history, and section 3 is what's left.

## 1. Outcome

**Before:** On a machine with nothing of DevLore on it, `writ self install` registered three layers that nobody had asked for, and registering a real one then failed after its clone had finished.

**After:** Such a machine installs `writ`, registers three layer repositories and deploys them, and `writ` reports exactly what happened, on every platform.

## 2. What shipped

| # | Result | Steps | When |
| --- | --- | --- | --- |
| 1 | `deploy` points its own link at a file that moved between layers | [#883](https://github.com/NobleFactor/devlore-cli/issues/883) | September 24, [#940](https://github.com/NobleFactor/devlore-cli/pull/940) |
| 2 | `status` works before the first deployment, and `deploy` needs no project: `common` and one project for each layer repository go without a name | [#756](https://github.com/NobleFactor/devlore-cli/issues/756), [#843](https://github.com/NobleFactor/devlore-cli/issues/843), [#850](https://github.com/NobleFactor/devlore-cli/issues/850) | September 26, [#954](https://github.com/NobleFactor/devlore-cli/pull/954) |
| 3 | What deploys to Debian deploys to Ubuntu, and what deploys to Fedora deploys to RHEL | [#860](https://github.com/NobleFactor/devlore-cli/issues/860) | September 30, [#992](https://github.com/NobleFactor/devlore-cli/pull/992) |

## 3. What remains

| # | Result | Steps |
| --- | --- | --- |
| 1 | `self install` claims only its own files, and registers no layer | [#840](https://github.com/NobleFactor/devlore-cli/issues/840), [#780](https://github.com/NobleFactor/devlore-cli/issues/780) |
| 2 | A command brings a layer's clone up to date | [#812](https://github.com/NobleFactor/devlore-cli/issues/812) |
| 3 | `deploy` judges only what it reads, and a dry run says what the real one would refuse | [#852](https://github.com/NobleFactor/devlore-cli/issues/852), [#819](https://github.com/NobleFactor/devlore-cli/issues/819), [#853](https://github.com/NobleFactor/devlore-cli/issues/853) |
| 4 | `deploy` reports what it did, and its help says how it works | [#842](https://github.com/NobleFactor/devlore-cli/issues/842), [#881](https://github.com/NobleFactor/devlore-cli/issues/881) |

The schedule's own proof is the layer journey, a scenario that runs all of this on every platform.

## 4. When it ends

The [Schedule issue](https://github.com/NobleFactor/devlore-cli/issues/894) has the deliverable. This roadmap agrees with what the schedule delivered when it closes.
