---
title: "Deploy removes what it stops planning, and the record keeps what writ placed until writ removes it"
issue: https://github.com/NobleFactor/devlore-cli/issues/960
status: active
created: 2026-12-20
updated: 2026-12-23
documents:
  - kind: Design
    path: docs/architecture/5.1-reconciliation.md
  - kind: Design of the root
    path: docs/architecture/4.5-fsroot-variants.md
  - kind: Design of the scopes
    path: docs/architecture/2.4-hermeticity-guarantees.md
---

# Plan: deploy removes what it stops planning

## 1. Summary

When a file leaves its layer, the next `writ deploy` removes the link or the copy writ placed for it, if it stands as writ made it. It does the same for the files of a layer the user unset. On develop at `cada9bd0` the file drops out of the record while its link stays on disk, and a later deploy refuses writ's own link as foreign. One pull request, on `fix/960-deploy-removes-what-it-drops`, makes the change and closes three issues:

1. [#960](https://github.com/NobleFactor/devlore-cli/issues/960): deploy leaves the links of removed sources on disk, and drops them from the record.
2. [#1256](https://github.com/NobleFactor/devlore-cli/issues/1256): deploy leaves the files of a layer the user unset, and can't tell that layer from one whose folder is missing.
3. [#1257](https://github.com/NobleFactor/devlore-cli/issues/1257): deploy records a scope as `home` or `system`, and its name is `Home` or `System`.

The change is in deploy, and in the lifetime that deploy writes. The other commands work as they do on develop. [5.1-reconciliation.md](../../architecture/5.1-reconciliation.md) states the rules, in "Lifetimes are generations" and "What deploy removes." They reverse Requirement 2 of [883-moved-file-repointed.md](883-moved-file-repointed.md): "deploy replaces the record, not the disk."

## Issue 960

Issue #960 is a bug. #971, the kept-snapshot work, absorbed it on 2026-09-28. On 2026-12-20 the Owner directed the Developer to build it on links into the layer clones, before #971, and a comment on #971 records the move. The change follows these rulings of the Owner:

1. **[#913](https://github.com/NobleFactor/devlore-cli/issues/913), 2026-09-22.** Deploy replaces the record. An entry that the new deployment doesn't hold leaves the record.
2. **A comment on [#971](https://github.com/NobleFactor/devlore-cli/issues/971), 2026-10-02.** Deploy removes what the replaced runs held and the new ones don't, if it's still as recorded, and reports what the user changed.
3. **[#916](https://github.com/NobleFactor/devlore-cli/issues/916), 2026-10-02.** Lifetimes are generations. A lifetime refers to runs and copies nothing, and a scope that a deploy ran and failed keeps its previous runs.
4. **In chat, 2026-12-22.** Deploy refuses while it can't read a registered layer. Under `--allow-dirty`, it leaves the link of an uncommitted adopted file alone.
5. **In chat, 2026-12-22.** The name of the scope is `Home`.

The Owner's words, for rulings 1, 2, 4 and 5:

```text
1. the new deployment is the record; what the previous record held and this one
   does not is gone from it
2. When deploy replaces a scope, it removes what the replaced runs held and
   the new ones do not, if still as recorded, and keeps and reports what was
   changed: home-manager's cleanup, which is #960's question.
4. I accept your recommendations here: [...] Two cases need your call: a
   registered layer that deploy can't read (I'd have deploy refuse and name
   it), and an uncommitted adopted file under --allow-dirty (I'd leave its
   link alone until it's committed).
5. The right name is Home, btw.
```

On 2026-12-22 the Owner also approved four choices:

1. A rendered template and a decrypted secret follow the same rule as a link: writ removes one only if it's still as writ wrote it.
2. Writ also removes a directory that a removal leaves empty.
3. A one-time survey finds the links the record no longer lists (phase 7). No code scans the store on each deploy.
4. [#1253](https://github.com/NobleFactor/devlore-cli/issues/1253) follows #960. It covers the four system files writ refused, `/etc/paths` among them. This change doesn't clear them.

## Issue 1256

Issue #1256 is a bug that the technical review of this change raised on 2026-12-22. After `writ repo unset`, deploy left the files of the layer in place, and it couldn't tell that layer from one whose folder is missing. [#851](https://github.com/NobleFactor/devlore-cli/issues/851) names `writ repo unset` as the verb that retires what a layer contributes, so ruling 1 covers the files of an unset layer. Ruling 4 covers the missing folder. Requirements 1 and 6 fix the bug, and rows 8 and 10 of the test plan cover it.

## Issue 1257

Issue #1257 is a bug that the technical review and the standards audit both found on 2026-12-22. Deploy recorded a scope as `home` or `system`, where `adopt` records `Home` or `System`, so one record could name a scope in two ways. By ruling 5, deploy records `Home` and `System` too. Row 16 of the test plan covers it.

## 2. Goals

1. **Converge.** After a source leaves its layer, one plain `writ deploy` removes what writ placed for it, and `writ reconcile` then exits 0. The exception is a file writ can't archive, such as a system file on a Mac, which [#1260](https://github.com/NobleFactor/devlore-cli/issues/1260) covers.
2. **Leave the user's files alone.** Deploy leaves a file the user changed, and reports it.
3. **Keep the record true.** An entry leaves the record when writ removes its file, or when a deploy finds the file changed or gone. A scope that fails drops nothing.

## 3. Current State

Read on develop at `cada9bd0`, on 2026-12-20 and 2026-12-22.

| Component | Status | Notes |
| --- | --- | --- |
| `deploy.BuildGraphs` (`plan.go:72`) | ❌ | plans only what the layers hold; nothing handles a file the plan dropped |
| `deploy.preflightConflicts` (`deploy.go:280`) | ⚠️ | reads the replaced record only under `stop` (line 282) |
| `deploy.runRootFor` (`plan.go:559`) | ⚠️ | spans the layers, so with a layer outside the home writ archives outside the home, or fails |
| `cli.Lifetime` (`lifetime.go:76`) | ⚠️ | holds its own runs only, so a scope that fails drops its entries |
| `getConfiguredRepo` (`commands.go:305`) | ⚠️ | leaves out a registered layer whose folder is missing, and says nothing |
| `encryption.DecryptSopsFile` (`provider.go:70`) | ❌ | records no digest of the file it writes, so `stop` refuses writ's own secret |
| `reconcile.classifyLink` | ⚠️ | names `writ deploy` as the repair for `dangling`, and deploy leaves the link |
| layer journey, step 3.3 (`scenario_layer_journey_test.go:1125`) | ⚠️ | asserts that the old links remain (#845) |

## 4. Requirements

### Requirement 1: deploy removes what it stops planning

`deploy.BuildGraphs` compares the record the deploy replaces with the plan. A *departure* is an entry whose target the plan doesn't name. The reason doesn't matter: the source left its layer, the user unset the layer, or the deploy leaves out the source's segment. For each departure that stands as writ made it, by `readback.Entry.AsRecorded`, the plan holds one `file.remove`. Each removal does the following:

1. Claims the kind writ placed, so it refuses a file that changes kind after planning.
2. Tolerates a file that's already gone.
3. Archives the file to the recovery site.
4. Prunes the directories it empties, up to the target root or to a directory the plan places a file under.
5. Runs before the directories and links of its target root, so a file can become a directory of the same name.

A removal joins the graph of its recorded target root, whatever name the record gives the scope. A target root with departures and no files gets a graph of removals alone. Pre-flight ignores a file that it reaches only through a link the same graph removes.

Deploy leaves a departure that isn't as writ made it, and reports it. Under `--allow-dirty`, it also leaves one whose source is in its layer's working tree and not in the pinned commit, because the plan comes from that commit. A failed removal fails its scope, which unwinds as it does for a failed link.

### Requirement 2: a lifetime refers to the runs that made what stands

Each run in `cli.Lifetime` records its scope. The lifetime that a deploy writes refers to these runs, and copies no entry:

1. The runs of the deploy itself.
2. The previous runs of a scope that the deploy ran and failed, ahead of the failed run.
3. The previous run that made a file the deploy leaves until the user commits its source. The reference names the file.

`readback.Fold` takes from a run the files that its reference names, or the whole run when it names none.

### Requirement 3: deploy says what it does

Deploy lists the files it removes and the files it leaves, with the reason, and its summary counts the removals. `--dry-run` shows each removal in the plan. When a scope fails, deploy names each file it no longer deploys that still stands, and says that the user can delete it.

### Requirement 4: the words

5.1 and its status file state the rules, what each command does with a file whose source left its layer, and what a lifetime refers to. The [encryption provider](../../architecture/3.5.13-encryption-provider.md) document, the guides to [managing environments](../../guides/writ/manage-environments.md) and [repositories](../../guides/writ/repositories.md), and the help of `deploy` and `repo unset` agree with it.

### Requirement 5: a run records the digest of a secret it decrypts

`DecryptSopsFile` claims its destination as its product, as `file.write_text` does, so the run's trace records the file's digest. The trace is a 0600 file, and it already records the digest of a secret that's also a template.

### Requirement 6: deploy refuses while it can't read a registered layer

When the folder that a registration names is missing or unreadable, deploy refuses before it plans, and names the layer and the folder. It would otherwise take the layer for one the user unset, and remove its files. With no layer registered at all, deploy refuses as on develop, and `writ decommission` removes the files.

### Requirement 7: the root of a run is its target root

`deploy.runRootFor` returns the scope's target root. Writ then archives what it removes or replaces under the home, wherever the layers lie. Design 2.4 confines the Home graph to `$HOME`, and says that a link to a source outside it works ("[Confinement and Source Reachability](../../architecture/2.4-hermeticity-guarantees.md#confinement-and-source-reachability)"). Design 4.5 anchors the root of the graph at the target, and uses it for writes alone ([section 5](../../architecture/4.5-fsroot-variants.md#5-why-the-unsandboxed-variants-go)). Two other texts name a wider root, and neither governs deploy:

1. A note in the scenario plan, [writ-deploy-scenario.md](../writ-deploy-scenario.md), has the root span the layers too. The note is of 2026-08-08, older than 4.5, and this change corrects it.
2. The ruling of 2026-10-02 on [#597](https://github.com/NobleFactor/devlore-cli/issues/597) confines "each adopt run" to the directory that holds both the scope's root and the layer. An adoption writes into the layer, and a deploy doesn't.

A run still reads the source of a template or a secret, so its root has to hold that source: the layer's snapshot, in writ's cache. The cache is in the home by default. When it's elsewhere, the root widens to hold it, as on develop. [#846](https://github.com/NobleFactor/devlore-cli/issues/846) moves the snapshots out of the cache, and named roots (#597) end the widening.

## 5. Implementation Phases

### Phase 1: The plan

- [x] This document, after the Owner's approval of 2026-12-22.

### Phase 2: The record

- [x] Requirement 2, with test rows 5 and 6.

### Phase 3: Deploy

- [x] Requirements 1, 3, 5, 6 and 7, with test rows 1 to 14.
- [x] The names `Home` and `System` for the scopes deploy records (#1257), with test row 16.

### Phase 4: The scenario

- [x] Step 3.3 asserts that the redeploy leaves no dangling link, and steps 3.4 and 3.5 that the record names none of the links it removed (test row 15).

### Phase 5: The words

- [x] Requirement 4.

### Phase 6: Gates

- [x] On 2026-12-23, on a Mac, `make vet`, `make test`, `make test-scenario` and `make lint` pass on the finished change. Lint ran with golangci-lint 2.14.0, not the pinned 2.15.0.
- [x] The Owner ruled on 2026-12-22 that the scenario jobs in CI replace the runs by hand on the two virtual machines. Those runs stay available for when someone judges them necessary.

The pull request shows CI's result for each commit. CI runs `make check` in full, with golangci-lint 2.15.0, and test row 15 on Linux, macOS and Windows, on both processor types of each.

### Phase 7: Recovery and closure

- [ ] Once per machine, before the first deploy with the change, the Owner runs `writ deploy --dry-run`, and deletes by hand each system file that it would remove. Every scope then succeeds, and its runs record their scope (section 7).
- [ ] Once per machine, after that deploy, the Owner surveys the home folder for links that a deploy dropped from the record before this change, and removes what the survey lists. The survey changes nothing. It walks the whole home folder, `~/Library` included, and skips `~/.devlore`, where writ archives what it removes:

  ```bash
  find "$HOME" -path "$HOME/.devlore" -prune -o \
    -type l -lname '*devlore/writ/repos/*' ! -exec test -e {} ';' -print
  ```

  It finds a link whose source no longer exists. It misses a dropped link whose source still exists; `stop` refuses that one if a deploy plans its target again.
- [ ] After the next file leaves a layer, a plain `writ deploy` converges the Owner's Mac. If it's a system file, the deploy of the System scope fails and names the file. The Owner deletes the file and deploys again.

## 6. Test Plan

Each row names its test and the defect that turns it red. The new tests cover deploy and the record. An existing test of `adopt` gains one assertion (row 16). In the tests of the other commands, only the names of the scopes change. Each test in `departure_integration_test.go` deploys from a layer that's a git repository outside the home, except the adoption in row 6, whose layer is inside it.

| Row | What it proves | Test | Level | Fails when |
| --- | --- | --- | --- | --- |
| 1 | A source deleted between two deploys: one `file.remove` removes the link, and its entry leaves the record | `TestExecute_RemovesALinkWhoseSourceLeft` | integration, deploy | the link or its entry stays |
| 2 | Deploy leaves a link the user re-pointed, and its entry leaves the record | `TestExecute_LeavesALinkTheUserRepointed` | integration, deploy | writ removes a link it didn't make |
| 3 | Deploy removes a rendered template and a decrypted secret whose sources left, and leaves them if the user edited them | `TestExecute_RemovesACopyWhoseSourceLeft`, `TestExecute_LeavesAnEditedCopy` | integration, deploy | writ judges a copy by its kind, not its digest |
| 4 | Every `--conflict` policy removes a departure; `--dry-run` shows the removal and changes nothing | `TestExecute_EveryPolicyRemovesDepartures`, `TestExecute_DryRunShowsRemovals` | integration, deploy | the removal depends on the policy |
| 5 | A scope that fails keeps its previous runs, in write order and ahead of the failed one, and the next deploy under `stop` succeeds | `TestExecute_AFailedScopeKeepsItsRecord`, `TestWriteLifetimeTrace_AFailedScopeKeepsItsPreviousRuns` | integration, deploy; unit, `cli` | a failed scope drops its entries |
| 6 | Under `--allow-dirty`, deploy leaves the link of an adopted file alone while the commit doesn't hold its source, brings back nothing else of the adoption's run, and accepts the link after the commit | `TestExecute_KeepsAnUncommittedAdoption`, `TestBuildGraphs_KeepsAnUncommittedAdoption`, `TestNextLifetime_RefersToTheRunsItKeeps` | integration, deploy and plan; unit, `cli` | the deploy removes the link, forgets who made it, keeps a file whose source the commit holds, or records a file again that it removed |
| 7 | A scope's last file leaves: a graph of removals alone removes it, also when the scope's directory left the layer | `TestExecute_RemovesAScopesLastFile`, `TestBuildGraphs_RemovesWhatTheNewDeploymentLacks` | integration, deploy and plan | the deploy skips the scope |
| 8 | Deploy removes the files of a layer the user unset, and of a segment it leaves out | `TestBuildGraphs_RemovesWhatTheNewDeploymentLacks` | integration, plan | it keeps a file the new deployment lacks |
| 9 | A failed removal unwinds its scope, keeps every entry, and names the file that still stands; the next deploy removes it | `TestExecute_AFailedRemovalKeepsTheRecord` | integration, deploy | a failed removal drops its entry, or the user can't tell which file to clear |
| 10 | Deploy refuses while a registered layer's folder is missing, and names the layer and the folder | `TestParseDeployConfig_RefusesALayerItCannotRead` | integration, `writ` | deploy takes the layer for an unset one |
| 11 | With the layer outside the home, and the folder that holds both closed to writing, deploy archives under the home everything it removes or replaces | `TestExecute_ArchivesUnderTheHome` | integration, deploy | the root of the run spans the layer |
| 12 | A file becomes a directory of the same name, with a file at any depth and whatever name the record gives the scope: the deploy succeeds, and changes nothing in the layer | `TestExecute_ADepartedLinkGivesWayToADirectory`, `TestBuildGraphs_RemovesWhatTheNewDeploymentLacks` | integration, deploy and plan | a removal gets a graph apart from the files under its root, pre-flight refuses, or a write follows the old link into the layer |
| 13 | A deploy under `stop` accepts the secret it decrypted | `TestExecute_RedeploysOverItsOwnCopy` | integration, deploy | the trace holds no digest |
| 14 | A directory that a new file goes into keeps its mode when the only file in it leaves | `TestExecute_KeepsADirectoryThePlanNeeds` | integration, deploy | the deploy removes the directory and makes it again |
| 15 | The layer journey, steps 3.3 to 3.5: after the move, the redeploy leaves no dangling link, and the record names none of the links it removed | `TestWritLayerJourneyScenario_Part3_Move` | scenario, on six platforms in CI | the old links remain, on disk or in the record |
| 16 | A deploy and an adoption both record the scope as `Home`, and an adoption records its target root | `TestBuildGraphs_RemovesWhatTheNewDeploymentLacks`, `TestAdopt_LeavesADeploymentRecord` | integration, plan; integration, `adopt` | one of them records `home`, or the adoption records another root |

All of them pass on 2026-12-23. Of the 14 tests in `departure_integration_test.go`, 12 fail on the code of develop. The other two guard what develop does right: `TestExecute_LeavesALinkTheUserRepointed` and `TestExecute_LeavesAnEditedCopy`. In copies of the change with eight of its rules taken out, the tests of rows 5, 6, 8, 9, 10 and 11 failed, each for its own rule.

These cases ran once by hand on 2026-12-22, on a Mac, with the built program and three layers outside the home:

1. `writ repo unset team`, then a deploy: it removed the layer's two files, and `reconcile` exited 0.
2. A deploy while the team layer's folder was missing: it refused, named the layer and the folder, and removed nothing. With the folder back, it deployed.
3. A deploy with no layer registered: it refused, and `writ decommission common` removed the files.
4. A template that changed and a link whose source left, with writ's cache outside the home: the deploy succeeded, and archived in the folder that holds the cache and the home. With that folder closed to writing, the scope failed, and deploy named the link that still stood.
5. A system file that left its layer: the System scope failed, because a Mac mounts `/` read-only. Deploy named the file, and the Home scope deployed.

No test covers these cases:

1. A file that replaces a directory of the same name. Pre-flight refuses it under `stop`, as on develop.
2. A layer whose commit holds nothing in a scope, while the scope's directory stays in the working tree, as an `rm` of its last file leaves it. The deploy fails before it plans, as on develop, and [#819](https://github.com/NobleFactor/devlore-cli/issues/819) covers it.
3. A scope that fails after a removal emptied a directory. By its code, the recovery site makes the directory again with mode 0755, whatever mode it had.
4. A deploy that plans no file and no removal. By its code, `deploy.Execute` then writes no lifetime, so the entry of a changed or missing file stays in the record until a deploy writes one.
5. A departure in a folder mounted from another filesystem. The archive is a rename, so the removal fails (#1260).
6. Rows 9, 11 and 14, and the deploy test of row 5, on Windows, where a directory has no mode bits.

## 7. Migration Path

No code reads an older format. Each run in the lifetime document gains a key, `scope`, and a reference to some files of a run gains another, `targets`. A run that a build of develop recorded has neither, and the document reads without conversion.

One limit follows, on the first deploy with this change alone. If a scope fails, its older runs name no scope, so the lifetime doesn't keep them, and the next deploy under `stop` refuses writ's own links, as on develop. The dry run of phase 7 prevents that. If it happens anyway, one deploy with `--conflict=replace` records the links again. It archives nothing, because the links stand as writ would make them. A file that the failed deploy didn't remove stays, and the survey of phase 7 finds it. On the Owner's Mac, that deploy has to wait for #1253, because it would also try to replace the four system files. Three runs on 2026-12-23, each over a record that a build of develop wrote, showed the refusal, the way out, and a first deploy after a dry run.

On 2026-12-22 a build of develop deployed three layers, which it recorded under the scope name `home`. The personal layer then moved its files and turned one into a directory, and the changed build deployed over that record. It refused nothing, placed 36 links, removed 18, and left none dangling. `reconcile` reported all 36 as linked, and the layer kept its own files.

On the Owner's Mac, the first deploy with this change does the following:

1. Accepts every link the current lifetime holds, as develop does.
2. Removes each file that lifetime holds and the plan doesn't name, if it stands as writ made it, and lists it. A system file is the exception, because a Mac gives writ no place to archive it. The dry run of phase 7 names such a file, and the Owner deletes it before this deploy. When one leaves its layer later, the System scope fails and deploy names the file. The Owner deletes the file and deploys again.
3. Misses a link that an earlier deploy dropped from the record. Phase 7 finds those.
4. Records each scope as `Home` or `System`. The record it replaces names them in lower case, which changes nothing: a removal joins the graph of its target root.

A secret that a build of develop decrypted has no digest in its record. `stop` refuses to replace it, as on develop, and a deploy that stops planning it leaves it. One deploy with `--conflict=replace` records its digest. The layers on the Owner's Mac held no encrypted file on 2026-12-22.

## 8. Files to Create/Modify

| File | Action | Purpose |
| --- | --- | --- |
| `docs/plans/fix/960-deploy-removes-what-it-drops.md` | Create | This plan |
| `cmd/writ/writ/deploy/departure.go` | Create | Requirement 1: departures and their removals |
| `cmd/writ/writ/deploy/plan.go`, `deploy.go`, `report.go` | Modify | Requirements 1, 2, 3 and 7, and the names `Home` and `System` (#1257) |
| `cmd/internal/cli/lifetime.go` and its test | Modify | Requirement 2; rows 5 and 6 |
| `cmd/writ/writ/readback/readback.go` | Modify | Requirement 2: the fold takes the files a reference names |
| `cmd/writ/writ/adopt/batch.go`, `decommission/decommission.go`, `upgrade/upgrade.go` | Modify | Requirement 2: each run records its scope; the names of the scopes in `decommission` (#1257) |
| `cmd/writ/writ/config.go` | Modify | Requirement 6 |
| `cmd/writ/writ/config_test.go` | Create | Row 10 |
| `pkg/op/provider/encryption/provider.go` | Modify | Requirement 5 |
| `cmd/writ/writ/commands.go`, `repo_cmd.go` | Modify | Requirement 4: the help of `deploy` and `repo unset` |
| `cmd/writ/writ/deploy/departure_integration_test.go`, `departure_plan_test.go` | Create | Rows 1 to 9, 11 to 14, and 16 |
| `cmd/writ/writ/deploy/manifest_matrix_test.go` | Modify | `BuildGraphs` takes the replaced record |
| `cmd/internal/cli/workflow.go`, `docs/guides/writ/graphs-and-traces.md` | Modify | The help and the guide show `--scope Home` (#1257) |
| `cmd/writ/writ/reconcile/report.go`, `pkg/op/origin.go`, `pkg/op/provider/plan/provider.go` | Modify | Comments that name the scopes (#1257) |
| `cmd/writ/writ/adopt/adopt_integration_test.go`, and the tests that name a scope | Modify | Row 16, and the names in the tests (#1257) |
| `cmd/writ/scenario_layer_journey_test.go` | Modify | Row 15 |
| `docs/architecture/5.1-reconciliation.md` and its status file, `3.5.13-encryption-provider.md` | Modify | Requirement 4 |
| `docs/guides/writ/manage-environments.md`, `repositories.md` | Modify | Requirement 4 |
| `docs/plans/writ-deploy-scenario.md` | Modify | Requirement 7: its note on the root |

## 9. Related Documents

- [#1253](https://github.com/NobleFactor/devlore-cli/issues/1253): the system files writ refused, which this change doesn't clear
- [#1254](https://github.com/NobleFactor/devlore-cli/issues/1254): the recovery site keeps the plain text of a removed secret
- [#1260](https://github.com/NobleFactor/devlore-cli/issues/1260): the files writ can't archive
- [#597](https://github.com/NobleFactor/devlore-cli/issues/597) and [#846](https://github.com/NobleFactor/devlore-cli/issues/846): named roots, and the place of the snapshots, which end the widening of Requirement 7
- [#761](https://github.com/NobleFactor/devlore-cli/issues/761): `adopt` works out its own system root
- [#819](https://github.com/NobleFactor/devlore-cli/issues/819): a layer that's empty in its commit but not in its folder fails every deploy
- [#845](https://github.com/NobleFactor/devlore-cli/issues/845): the whole job of `upgrade`; this change does its orphan row, and it stays open
- [#916](https://github.com/NobleFactor/devlore-cli/issues/916) and [#926](https://github.com/NobleFactor/devlore-cli/issues/926): the rest of "Lifetimes are generations," from `--scope` on
- [#923](https://github.com/NobleFactor/devlore-cli/issues/923): the words of `reconcile`; this change answers its open question 1, the leftover on disk
- [883-moved-file-repointed.md](883-moved-file-repointed.md): `AsRecorded`, and the position this plan reverses
- [922-lifetime-fold.md](../feature/922-lifetime-fold.md): the lifetime the record is a fold of
- The cleanup by hand of DANOBLE-UD24-1 on 2026-10-01: [personal#236](https://github.com/David-Noble-at-work/personal/issues/236)

## 10. Decisions made while building

The Developer made four decisions while building the change:

1. **A run's trace holds the digest of each secret it decrypts.** Writ distinguishes its own secret from an edited one by that digest, so the first approved choice depends on it. The trace is a 0600 file, and it already held the digest of a secret that's also a template.
2. **A file can become a directory of the same name in one deploy.** On develop, pre-flight reaches the new file through the old link and refuses the deploy under `stop`. The deploy removes that link first, so nothing occupies the path.
3. **A failed removal fails its scope.** The executor unwinds a scope when one of its units fails, as it does for a failed link. The scope keeps its previous runs, so the next deploy tries again. An earlier version of this change left a file it couldn't archive, and reported success. Requirement 7 made that rule unnecessary for a home whose layers lie elsewhere, and #1260 covers what still fails.
4. **A reference to a run can name some of its files.** To keep one file, a lifetime needs the run that made it, and not the other files of that run, which later deploys may have removed. The reference therefore names the files it's for. It copies no entry, as ruling 3 requires.
