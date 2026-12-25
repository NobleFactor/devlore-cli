---
title: "The execution model, iteration 1: roadmap"
type: Roadmap
status: Draft
created: 2026-12-24
updated: 2026-12-24
owner: "NobleFactor/devlore"
issue: https://github.com/NobleFactor/devlore-cli/issues/1127
---

# The execution model, iteration 1: roadmap

[Schedule](https://github.com/orgs/NobleFactor/projects/29/views/2?filterQuery=schedule%3A%22the+execution+model%2C+iteration+1%22) · [Schedule issue](https://github.com/NobleFactor/devlore-cli/issues/1127)

This schedule began on 2026-10-21, before a schedule needed a roadmap. Its steps supply this one, written on 2026-12-24. Section 2 is history, and section 3 is what's left.

## 1. Outcome

**Before:** `writ` couldn't deploy a system's files from an ordinary shell. Each privileged call ran `sudo -n` by itself, and nothing decided who may run what.

**After:** The authorization provider and the command provider work against a stand-in for the DevLore Broker, whose interface is final. Every privileged command goes through it, and a system deployment from an ordinary shell succeeds.

## 2. What shipped

| # | Result | Steps | When |
| --- | --- | --- | --- |
| 1 | The broker has its interface, and a stand-in inside the process runs commands behind it | [#1129](https://github.com/NobleFactor/devlore-cli/issues/1129), [#1130](https://github.com/NobleFactor/devlore-cli/issues/1130) | October 23, [#1140](https://github.com/NobleFactor/devlore-cli/pull/1140) and [#1143](https://github.com/NobleFactor/devlore-cli/pull/1143) |
| 2 | The specifications say what the Owner decided on October 23 and 24 | [#1159](https://github.com/NobleFactor/devlore-cli/issues/1159) | October 24, [#1173](https://github.com/NobleFactor/devlore-cli/pull/1173) |
| 3 | The console loses no output however slow its reader is, and narration is exactly what the command wrote | [#1131](https://github.com/NobleFactor/devlore-cli/issues/1131), [#1151](https://github.com/NobleFactor/devlore-cli/issues/1151) | October 25, [#1176](https://github.com/NobleFactor/devlore-cli/pull/1176) and [#1178](https://github.com/NobleFactor/devlore-cli/pull/1178) |

## 3. What remains

| # | Result | Steps |
| --- | --- | --- |
| 1 | The authorization provider has its types, its broker for the machine's own accounts, its checks before a run, and its Starlark | [#1132](https://github.com/NobleFactor/devlore-cli/issues/1132), [#1133](https://github.com/NobleFactor/devlore-cli/issues/1133), [#1134](https://github.com/NobleFactor/devlore-cli/issues/1134), [#1135](https://github.com/NobleFactor/devlore-cli/issues/1135) |
| 2 | No package runs `sudo -n` by itself | [#527](https://github.com/NobleFactor/devlore-cli/issues/527) |
| 3 | The command provider runs through the broker, returns a result or an error, and reports each command's start and end | [#1136](https://github.com/NobleFactor/devlore-cli/issues/1136), [#1153](https://github.com/NobleFactor/devlore-cli/issues/1153), [#1154](https://github.com/NobleFactor/devlore-cli/issues/1154) |
| 4 | `writ repo set` narrates like every other command | [#1152](https://github.com/NobleFactor/devlore-cli/issues/1152) |
| 5 | A system deployment works on a real machine: one step in a private repository | Not named here |

Three more iterations follow, each a schedule of its own: the broker on another host, the command runner, and the bus between them.

## 4. When it ends

The [Schedule issue](https://github.com/NobleFactor/devlore-cli/issues/1127) has the deliverable. This roadmap agrees with what the schedule delivered when it closes.
