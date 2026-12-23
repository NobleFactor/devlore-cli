---
title: "Deploy removes what it stops planning, and the record keeps what writ placed until writ removes it"
issue: https://github.com/NobleFactor/devlore-cli/issues/960
status: active
created: 2026-12-20
updated: 2026-12-22
---

# Plan: deploy removes what it stops planning

## 1. Summary

When a file leaves its layer, the next `writ deploy` removes the link or the copy writ placed for it, if it stands as writ made it and the deploy can archive it. On develop at `cada9bd0` the file drops out of the record while its link stays on disk, and a later deploy refuses writ's own link as foreign. One pull request, on `fix/960-deploy-removes-what-it-drops`, makes the change and closes [#960](https://github.com/NobleFactor/devlore-cli/issues/960). It changes deploy, and the record deploy writes. It also closes [#1257](https://github.com/NobleFactor/devlore-cli/issues/1257): deploy now records a scope as `Home` or `System`, as `adopt` does. The other commands work as they do on develop.

The rule is the Owner's ruling of 2026-10-02, in a comment on [#971](https://github.com/NobleFactor/devlore-cli/issues/971):

```text
When deploy replaces a scope, it removes what the replaced runs held and the
new ones do not, if still as recorded, and keeps and reports what was changed:
home-manager's cleanup, which is #960's question.
```

The section "What deploy removes" of [5.1-reconciliation.md](../../architecture/5.1-reconciliation.md) states the rule, and what each command does with a file whose source left its layer. The rule reverses Requirement 2 of [883-moved-file-repointed.md](883-moved-file-repointed.md): "deploy replaces the record, not the disk."

## Issue 960

Issue #960 is a bug. #971, the kept-snapshot work, absorbed it on 2026-09-28. On 2026-12-20 the Owner directed the Developer to build it on links into the layer clones, before #971, and a comment on #971 records the move. On 2026-12-22 the Owner approved four choices:

1. A rendered template and a decrypted secret follow the same rule as a link: writ removes one only if it's still as writ wrote it.
2. Writ also removes a directory that a removal leaves empty.
3. A one-time survey finds the links the record no longer lists (phase 7). No code scans the store on each deploy.
4. [#1253](https://github.com/NobleFactor/devlore-cli/issues/1253) follows #960. It covers the four system files writ refused, `/etc/paths` among them. This change doesn't clear them.

## 2. Goals

1. **Converge.** After a source leaves its layer, one plain `writ deploy` removes what writ placed for it, and `writ reconcile` then exits 0. The exception is a file that the deploy can't archive, which [#1260](https://github.com/NobleFactor/devlore-cli/issues/1260) covers.
2. **Leave the user's files alone.** Deploy leaves a file the user changed, and reports it.
3. **Keep the record true.** An entry leaves the record when writ removes its file, or when a deploy finds the file changed or gone. A deploy that fails drops nothing.

## 3. Current State

Read on develop at `cada9bd0`, on 2026-12-20 and 2026-12-22.

| Component | Status | Notes |
| --- | --- | --- |
| `deploy.BuildGraphs` (`plan.go:72`) | ❌ | plans only what the layers hold; nothing handles a file the plan dropped |
| `deploy.preflightConflicts` (`deploy.go:280`) | ⚠️ | reads the replaced record only under `stop` (line 282) |
| `cli.Lifetime` (`lifetime.go:76`) | ⚠️ | holds runs only, so a scope that fails drops its entries |
| `encryption.DecryptSopsFile` (`provider.go:70`) | ❌ | records no digest of the file it writes, so `stop` refuses writ's own secret |
| `reconcile.classifyLink` | ⚠️ | names `writ deploy` as the repair for `dangling`, and deploy leaves the link |
| layer journey, step 3.3 (`scenario_layer_journey_test.go:1125`) | ⚠️ | asserts that the old links remain (#845) |

## 4. Requirements

### Requirement 1: deploy removes what it stops planning

`deploy.BuildGraphs` compares the record the deploy replaces with the plan. A *departure* is an entry whose target the plan doesn't name. For each departure that stands as writ made it, by `readback.Entry.AsRecorded`, the plan holds one `file.remove`. Each removal does the following:

1. Claims the kind writ placed, so it refuses a file that changes kind after planning.
2. Tolerates a file that's already gone.
3. Archives the file to the recovery site.
4. Prunes the directories it empties, up to the target root or to a directory the plan places a file under.
5. Runs before the directories and links of its target root, so a file can become a directory of the same name.

A target root with departures and no files gets a graph of removals alone. A failed removal fails its scope, which unwinds as it does for a failed link. Deploy leaves a departure that isn't as writ made it. Under `--allow-dirty`, it also leaves one whose source is still a file in its layer's working tree, because the plan comes from the pinned commit.

A removal joins the graph of its recorded target root, whatever name the record gives the scope. It therefore runs before that graph places anything under the root. Pre-flight ignores a file that it reaches only through a link the same graph removes.

Deploy leaves a departure that its run can't archive, reports it, and keeps its entry. Without this rule, one such file would fail every deploy. The archive is a rename to the recovery site under the run's root, so the account has to be able to write there, and the file has to be on the same filesystem. For the system scope that root is `/`, which a Mac mounts read-only. When the layers lie outside the home, as [the base layer of a sandbox](https://github.com/NobleFactor/noblefactor-engprod/blob/develop/docs/architecture/workstation/2-sandbox.decisions.md#wsb-004) does, it's the folder that holds both.

The first deploy that can archive the file removes it. If the plan places a file under such a departure, the removal stays in the plan and the scope fails, so a deploy never writes below a link it leaves. The check is for Unix. On Windows the removal itself finds out.

A deploy judges only the directories it reads. It leaves the files, and the entries, of a layer that isn't configured and of a directory named for an extra segment it leaves unset. `writ deploy` has no flag that names a scope, so it judges both scopes of every layer it reads. Projects need no check: a deploy selects every project the record holds.

### Requirement 2: the record carries what stands

`cli.Lifetime` gains `carried`, a list of entries. Deploy mints its lifetime with the replaced record's entries whose files stand as writ made them, and with the entries it doesn't judge. `readback.Fold` starts from them, so a run's receipt replaces or removes a carried entry, and an entry no receipt names stays.

### Requirement 3: deploy says what it does

Deploy lists the files it removes and the files it leaves, with the reason, and its summary counts the removals. `--dry-run` shows each removal in the plan.

### Requirement 4: the words

5.1 and its status file state the rule, what each command does with a file whose source left its layer, and what a lifetime carries. The [encryption provider](../../architecture/3.5.13-encryption-provider.md) document, the [manage-environments guide](../../guides/writ/manage-environments.md) and the help of `deploy` agree with it.

### Requirement 5: a run records the digest of a secret it decrypts

`DecryptSopsFile` claims its destination as its product, as `file.write_text` does, so the run's trace records the file's digest. The trace is a 0600 file, and it already records the digest of a secret that's also a template.

## 5. Implementation Phases

### Phase 1: The plan

- [x] This document, after the Owner's approval of 2026-12-22.

### Phase 2: The record

- [x] Requirement 2, with test rows 8 and 10.

### Phase 3: Deploy

- [x] Requirements 1, 3 and 5, with test rows 1 to 7, 9, 11 to 14, 17 and 18.
- [x] The names `Home` and `System` for the scopes deploy records (#1257), with test row 16. The Owner ruled on 2026-12-22 that `Home` is the right name.

### Phase 4: The scenario

- [x] Step 3.3 asserts that the redeploy leaves no dangling link, and steps 3.4 and 3.5 that the record names none of the links it removed (test row 15).

### Phase 5: The words

- [x] Requirement 4.

### Phase 6: Gates

- [x] On 2026-12-22, in a copy of develop at `cada9bd0` without its `.git`, `make vet` and `make complexity` pass, and both writ scenarios pass. `make test` passes 4,335 tests and fails two of `cmd/star/star`, which fail there without the change too. `make lint` ran with golangci-lint 2.14.0, not the pinned 2.15.0, and found nothing.
- [x] CI ran `make check` in full at `1fc866f3`, with golangci-lint 2.15.0, and all 26 checks passed. Its scenario jobs ran test row 15 on Linux, macOS and Windows, on both processor types of each.
- [x] The Owner ruled on 2026-12-22 that the scenario jobs in CI replace the runs by hand on the two virtual machines. Those runs stay available for when someone judges them necessary.

### Phase 7: Recovery and closure

- [ ] Once per machine, after installing the change, the Owner surveys the home folder for links that a deploy dropped from the record before this change, and removes what the survey lists. The survey changes nothing. It walks the whole home folder, `~/Library` included:

  ```bash
  find "$HOME" -type l -lname '*devlore/writ/repos/*' \
    ! -exec test -e {} ';' -print
  ```

  It finds a link whose source no longer exists. It misses a dropped link whose source still exists; `stop` refuses that one if a deploy plans its target again.
- [ ] After the next file leaves a layer, a plain `writ deploy` converges the Owner's Mac, and #960 closes.

## 6. Test Plan

Each row names its test and the defect that turns it red. The new tests cover deploy and the record. An existing test of `adopt` gains one assertion (row 16). In the tests of the other commands, only the names of the scopes change.

| Row | What it proves | Test | Level | Fails when |
| --- | --- | --- | --- | --- |
| 1 | A source deleted between two deploys: one `file.remove` removes the link, and its entry leaves the record | `TestExecute_RemovesALinkWhoseSourceLeft` | integration, deploy | the link or its entry stays |
| 2 | Deploy leaves a link the user re-pointed, and its entry leaves the record | `TestExecute_LeavesALinkTheUserRepointed` | integration, deploy | writ removes a link it didn't make |
| 3 | Deploy removes a rendered template and a decrypted secret whose sources left, and leaves them if the user edited them | `TestExecute_RemovesACopyWhoseSourceLeft`, `TestExecute_LeavesAnEditedCopy` | integration, deploy | writ judges a copy by its kind, not its digest |
| 4 | Every `--conflict` policy removes a departure; `--dry-run` shows the removal and changes nothing | `TestExecute_EveryPolicyRemovesDepartures`, `TestExecute_DryRunShowsRemovals` | integration, deploy | the removal depends on the policy |
| 5 | A scope that fails keeps every entry, and the next deploy under `stop` succeeds | `TestExecute_AFailedScopeKeepsItsRecord` | integration, deploy | a failed scope drops its entries |
| 6 | Under `--allow-dirty`, a file adopted and not yet committed keeps its link | `TestBuildGraphs_KeepsAnUncommittedAdoption` | integration, plan | the deploy removes the adopted link |
| 7 | A scope's last file leaves: a graph of removals alone removes it, also when the scope's directory left the layer | `TestExecute_RemovesAScopesLastFile`, `TestBuildGraphs_JudgesOnlyWhatItReads` | integration, deploy and plan | the deploy skips the scope |
| 8 | A lifetime keeps each carried entry whole, and the fold starts from them | `TestLifetime_KeepsTheCarriedEntries`, `TestFold_StartsFromTheCarriedEntries` | unit, `cli`; integration, `readback` | the fold reads the runs alone |
| 9 | A failed removal unwinds its scope and keeps every entry, and the next deploy removes the file | `TestExecute_AFailedRemovalKeepsTheRecord` | integration, deploy | a failed removal drops its entry |
| 10 | A record with no `carried` key, as a build of develop writes it: the next deploy under `stop` refuses nothing and removes nothing | `TestExecute_ReadsARecordWithNoCarriedEntries` | integration, deploy | writ refuses its own links, as in #864 |
| 11 | A deploy leaves the files and the entries of a layer it doesn't read, and of a segment it leaves unset | `TestBuildGraphs_JudgesOnlyWhatItReads` | integration, plan | it removes a file from a directory it didn't read |
| 12 | A file becomes a directory of the same name, with a file at any depth and whatever name the record gives the scope: the deploy succeeds, and changes nothing in the layer | `TestExecute_ADepartedLinkGivesWayToADirectory`, `TestBuildGraphs_JudgesOnlyWhatItReads` | integration, deploy and plan | a removal gets a graph apart from the files under its root, pre-flight refuses, or a write follows the old link into the layer |
| 13 | A deploy under `stop` accepts the secret it decrypted | `TestExecute_RedeploysOverItsOwnCopy` | integration, deploy | the trace holds no digest |
| 14 | A directory that a new file goes into keeps its mode when the only file in it leaves | `TestExecute_KeepsADirectoryThePlanNeeds` | integration, deploy | the deploy removes the directory and makes it again |
| 15 | The layer journey, steps 3.3 to 3.5: after the move, the redeploy leaves no dangling link, and the record names none of the links it removed | `TestWritLayerJourneyScenario_Part3_Move` | scenario, on six platforms in CI | the old links remain, on disk or in the record |
| 16 | A deploy and an adoption both record the scope as `Home`, and an adoption records its target root | `TestBuildGraphs_JudgesOnlyWhatItReads`, `TestAdopt_LeavesADeploymentRecord` | integration, plan; integration, `adopt` | one of them records `home`, or the adoption records another root |
| 17 | A deploy that can't archive a departure succeeds, places what's new, and leaves the departure and its entry; the next deploy that can archive the file removes it | `TestExecute_LeavesAFileItCannotArchive`, `TestCanArchive` | integration, deploy; unit, deploy | one such file fails every deploy |
| 18 | When the plan places a file under a departure that the deploy can't archive, the scope fails under every policy, and the layer keeps its own file | `TestExecute_FailsWhenAFileItCannotArchiveIsInTheWay` | integration, deploy | the deploy leaves the old link and carries on |

On 2026-12-22 the 17 tests of rows 1 to 14 ran on the change, and all of them pass. Row 15 passes too. The 13 tests that compile on develop ran on its code, and 10 fail there. The other three guard what develop does right: `TestExecute_LeavesALinkTheUserRepointed`, `TestExecute_LeavesAnEditedCopy` and `TestExecute_ReadsARecordWithNoCarriedEntries`. The four tests of rows 6, 8 and 11 use declarations develop doesn't have.

The three tests of rows 17 and 18 pass too. In a copy of the change, `TestExecute_LeavesAFileItCannotArchive` fails without the rule. `TestExecute_FailsWhenAFileItCannotArchiveIsInTheWay` fails, under `skip`, without the exception for a file in the way.

No test covers these cases:

1. A file that replaces a directory of the same name. Pre-flight refuses it under `stop`, as on develop.
2. A layer whose commit holds nothing in a scope, while the scope's directory stays in the working tree, as an `rm` of its last file leaves it. The deploy fails before it plans: `open …/Home: no such file or directory`. The code that fails is in the `tree` and `segment` packages, which this change leaves alone.
3. A scope that fails after a removal emptied a directory. By its code, the recovery site makes the directory again with mode 0755, whatever mode it had.
4. A deploy that plans no file and no removal. By its code, `deploy.Execute` then writes no lifetime, so the entry of a changed or missing file stays in the record until a deploy writes one.
5. Rows 5, 9, 14, 17 and 18 on Windows, where a directory has no mode bits.
6. A whole deploy whose departure is on another filesystem than the recovery site. `TestCanArchive` covers the check alone.

## 7. Migration Path

No code reads an older format. The lifetime document gains one optional key, `carried`. A record that a build of develop wrote has none, and it reads without conversion. On 2026-12-22 a build of develop deployed three layers, which it recorded under the scope name `home`. The personal layer then moved its files and turned one into a directory, and the changed build deployed over that record. It refused nothing, placed 36 links, removed 18, and left none dangling. `reconcile` reported all 36 as linked, and the layer kept its own files.

On the Owner's Mac, the first deploy with this change does the following:

1. Accepts every link the current lifetime holds, as develop does.
2. Removes each file that lifetime holds and the plan doesn't name, if it stands as writ made it, and lists it.
3. Misses a link that an earlier deploy dropped from the record. Phase 7 finds those.
4. Records each scope as `Home` or `System`. The record it replaces names them in lower case, which changes nothing: a removal joins the graph of its target root.

A secret that a build of develop decrypted has no digest in its record. `stop` refuses to replace it, as on develop, and a deploy that stops planning it leaves it. One deploy with `--conflict=replace` records its digest. The layers on the Owner's Mac held no encrypted file on 2026-12-22.

## 8. Files to Create/Modify

| File | Action | Purpose |
| --- | --- | --- |
| `docs/plans/fix/960-deploy-removes-what-it-drops.md` | Create | This plan |
| `cmd/writ/writ/deploy/departure.go` | Create | Requirement 1: departures and their removals |
| `cmd/writ/writ/deploy/archive_unix.go` and its test, `archive_windows.go` | Create | Requirement 1: whether a run can archive a file; row 17 |
| `cmd/writ/writ/deploy/plan.go`, `deploy.go`, `report.go` | Modify | Requirements 1, 2 and 3 |
| `cmd/internal/cli/lifetime.go` and its test | Modify | Requirement 2: the carried entries; row 8 |
| `cmd/writ/writ/readback/readback.go` and its test | Modify | Requirement 2: the fold starts from them; row 8 |
| `pkg/op/provider/encryption/provider.go` | Modify | Requirement 5 |
| `cmd/writ/writ/commands.go` | Modify | Requirement 4: the help of `deploy` |
| `cmd/writ/writ/deploy/departure_integration_test.go`, `departure_plan_test.go` | Create | Rows 1 to 7, 9 to 14, 17 and 18 |
| `cmd/writ/writ/deploy/manifest_matrix_test.go` | Modify | `BuildGraphs` takes the replaced record |
| `cmd/writ/writ/deploy/plan.go` and `deploy.go`, `cmd/writ/writ/decommission/decommission.go` | Modify | The names `Home` and `System` (#1257) |
| `cmd/internal/cli/workflow.go`, `docs/guides/writ/graphs-and-traces.md` | Modify | The help and the guide show `--scope Home` (#1257) |
| `cmd/writ/writ/adopt/adopt_integration_test.go`, and the tests that name a scope | Modify | Row 16, and the names in the tests (#1257) |
| `cmd/writ/scenario_layer_journey_test.go` | Modify | Row 15 |
| `docs/architecture/5.1-reconciliation.md` and its status file, `3.5.13-encryption-provider.md` | Modify | Requirement 4 |
| `docs/guides/writ/manage-environments.md` | Modify | Requirement 4 |

## 9. Related Documents

- [#960](https://github.com/NobleFactor/devlore-cli/issues/960): the bug
- [#971](https://github.com/NobleFactor/devlore-cli/issues/971): kept snapshots; it carries the ruling of 2026-10-02
- [#1253](https://github.com/NobleFactor/devlore-cli/issues/1253): the system files writ refused, which this change doesn't clear
- [#1254](https://github.com/NobleFactor/devlore-cli/issues/1254): the recovery site keeps the plain text of a removed secret
- [#1256](https://github.com/NobleFactor/devlore-cli/issues/1256): the files of a layer the user unset, which this change leaves
- [#1257](https://github.com/NobleFactor/devlore-cli/issues/1257): the two spellings of a scope in the record, which this change fixes
- [#1258](https://github.com/NobleFactor/devlore-cli/issues/1258): `adopt` records `/` for a system file, whatever root the configuration names
- [#1260](https://github.com/NobleFactor/devlore-cli/issues/1260): the files writ can't archive, which this change leaves
- [#845](https://github.com/NobleFactor/devlore-cli/issues/845): the whole job of `upgrade`; this change does its orphan row, and it stays open
- [#923](https://github.com/NobleFactor/devlore-cli/issues/923): the words of `reconcile`; this change answers its open question 1, the leftover on disk
- [883-moved-file-repointed.md](883-moved-file-repointed.md): `AsRecorded`, and the position this plan reverses
- [922-lifetime-fold.md](../feature/922-lifetime-fold.md): the lifetime the record is a fold of
- The cleanup by hand of DANOBLE-UD24-1 on 2026-10-01: [personal#236](https://github.com/David-Noble-at-work/personal/issues/236)

## 10. Decisions made while building

The Developer made five decisions while building the change:

1. **A deploy leaves the files of a layer that isn't configured, and of a segment it leaves unset.** It doesn't read those directories, so it can't know that their files left. Removing them would delete files that a user only left out of one run, or every file of a layer whose folder is missing for a while. #1256 covers a layer that the user unset.
2. **A run's trace holds the digest of each secret it decrypts.** Writ distinguishes its own secret from an edited one by that digest, so the first approved choice depends on it. The trace is a 0600 file, and it already held the digest of a secret that's also a template.
3. **A file can become a directory of the same name in one deploy.** On develop, pre-flight reaches the new file through the old link and refuses the deploy under `stop`. The deploy removes that link first, so nothing occupies the path.
4. **A failed removal fails its scope.** The executor unwinds a scope when one of its units fails, as it does for a failed link. The record keeps every entry, so the next deploy tries again.
5. **A deploy leaves a file it can't archive.** The first three commits planned its removal, which failed on that deploy and on every later one. A deploy on develop succeeds there. A sandbox runs `writ deploy` at each start and stops if it fails. The file's dead link therefore stays, as on develop, but the record and `reconcile` still name it. #1260 covers where writ archives such a file.
