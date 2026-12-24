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
  - kind: Design of the file provider
    path: docs/architecture/3.5.4-file-provider.md
---

# Plan: deploy removes what it stops planning

## 1. Summary

When a file leaves its layer, the next `writ deploy` removes the link or the copy writ placed for it, if it stands as writ made it. It does the same for the files of a layer the user unset. On develop at `cada9bd0` the file drops out of the record while its link stays on disk, and a later deploy refuses writ's own link as foreign. One pull request, on `fix/960-deploy-removes-what-it-drops`, makes the change and closes eight issues:

1. [#960](https://github.com/NobleFactor/devlore-cli/issues/960): deploy leaves the links of removed sources on disk, and drops them from the record.
2. [#1256](https://github.com/NobleFactor/devlore-cli/issues/1256): deploy leaves the files of a layer the user unset, and can't tell that layer from one whose folder is missing.
3. [#1257](https://github.com/NobleFactor/devlore-cli/issues/1257): deploy records a scope as `home` or `system`, and its name is `Home` or `System`.
4. [#1262](https://github.com/NobleFactor/devlore-cli/issues/1262): under `--conflict=skip`, deploy leaves writ's own old files in place, and records files it didn't place.
5. [#1263](https://github.com/NobleFactor/devlore-cli/issues/1263): `reconcile` calls every link to a directory dangling.
6. [#1264](https://github.com/NobleFactor/devlore-cli/issues/1264): removing the last file below a directory that the user linked elsewhere deletes the user's link.
7. [#1265](https://github.com/NobleFactor/devlore-cli/issues/1265): a link that writ places through a linked directory can lead nowhere, and the record vouches for it.
8. [#831](https://github.com/NobleFactor/devlore-cli/issues/831): under `stop`, deploy doesn't see what stands where a directory goes, and replaces a link that the user has there.

Most of the change is in deploy, and in the lifetime that deploy writes. The fixes for #1263, #1264 and #1265 are in code that the commands share: the file provider, the record's own judgment, and `reconcile`. Apart from them, the other commands work as they do on develop. [5.1-reconciliation.md](../../architecture/5.1-reconciliation.md) states the rules, in "Lifetimes are generations," "What deploy removes," "What `--conflict=skip` leaves" and "Reconcile's words." They reverse Requirement 2 of [883-moved-file-repointed.md](883-moved-file-repointed.md): "deploy replaces the record, not the disk."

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

## Issue 1262

Issue #1262 is a bug that the Developer found on 2026-12-23, while answering a question of the technical review. Under `--conflict=skip`, deploy left a link dead when its source moved to another layer, and it recorded the user's own file as writ's. With the removal that this change adds, a later deploy would then have taken that file away. The Owner's Mac needs `skip`, because the default policy refuses four system files there ([#1253](https://github.com/NobleFactor/devlore-cli/issues/1253)), so links like the ones #960 describes would have stayed dead on it. Requirement 8 fixes the bug, and rows 12 and 17 to 21 of the test plan cover it.

## Issue 831

Issue #831 is a bug of 2026-09-06. The contract of `--conflict=stop` is to refuse and to name everything in the way, and pre-flight looks only at files. [#822](https://github.com/NobleFactor/devlore-cli/issues/822) made the file provider obey the policy for a directory, so a deploy under `stop` no longer fails there. It archives the user's link and says nothing. An earlier version of this change took what develop does under `skip` for the rule, and placed files through the user's link. On 2026-12-23 the Owner asked: "are you sure that the code is right and the design is wrong?" The design is right, so the code now follows it. Requirement 8 covers the bug, and row 19 of the test plan.

## Issue 1263

Issue #1263 is a bug that `writ reconcile` showed on the Owner's Mac on 2026-12-23. It calls every link to a directory `dangling`. The base layer ships 20 of them, for the skills of the agents' hosts, so `reconcile` would exit 1 on that Mac after every deploy, and Goal 1 couldn't hold there. Requirement 10 fixes the bug, and row 26 of the test plan covers it.

## Issue 1264

Issue #1264 is a bug that the technical review found on 2026-12-23. A user can keep a directory elsewhere and link it back. When writ removes the last file below that directory, it deletes the user's link as though the link were an empty directory. On develop only `writ decommission --prune` does this. The removals that this change adds would have brought it to every deploy. Past an absolute link, they would also have failed the whole scope, on every deploy. Requirement 1 covers both, and so do rows 22 and 23 of the test plan.

## Issue 1265

Issue #1265 is a bug that the technical review found on 2026-12-23. Writ stores a link's path relative to the directory that the target's path names. The system reads it from the directory that holds the link. Those are two directories when the path goes through a link, and unless they sit equally deep, the link leads nowhere. On a Mac that reaches every link below `/etc`, which is itself a link to `private/etc`. Requirement 9 fixes the bug, and rows 24, 25 and 27 of the test plan cover it.

## 2. Goals

1. **Converge.** After a source leaves its layer or moves to another one, the next deploy that runs brings writ's files into line, and `writ reconcile` then exits 0. That holds under every `--conflict` policy. The exception is a file writ can't archive, such as a system file on a Mac, which [#1260](https://github.com/NobleFactor/devlore-cli/issues/1260) covers.
2. **Leave the user's files alone.** Deploy leaves a file the user made or changed, and reports it, unless the user asks for `--conflict=replace`. No removal deletes a link that the user made to a directory.
3. **Keep the record true.** An entry leaves the record when writ removes its file, or when a deploy finds the file changed or gone. A scope that fails drops nothing. The record holds a file only if writ placed it, or if it already was the link that writ would make.

## 3. Current State

Read on develop at `cada9bd0`, in the four days up to 2026-12-23.

| Component | Status | Notes |
| --- | --- | --- |
| `deploy.BuildGraphs` (`plan.go:72`) | ❌ | plans only what the layers hold; nothing handles a file the plan dropped |
| `deploy.preflightConflicts` (`deploy.go:280`) | ⚠️ | reads the replaced record only under `stop` (line 282), and looks at files alone, so the run archives a link that stands for a directory; under `skip`, the run leaves writ's own old files, and the record holds files writ didn't place |
| `deploy.runRootFor` (`plan.go:559`) | ⚠️ | spans the layers, so with a layer outside the home writ archives outside the home, or fails |
| `cli.Lifetime` (`lifetime.go:76`) | ⚠️ | holds its own runs only, so a scope that fails drops its entries |
| `getConfiguredRepo` (`commands.go:305`) | ⚠️ | leaves out a registered layer whose folder is missing, and says nothing |
| `encryption.DecryptSopsFile` (`provider.go:70`) | ❌ | records no digest of the file it writes, so `stop` refuses writ's own secret; it also writes past the `--conflict` policy, so under `skip` a secret overwrites the user's file |
| `reconcile.classifyLink` (`reconcile.go:137`) | ⚠️ | names `writ deploy` as the repair for `dangling`, and deploy leaves the link; calls every link to a directory `dangling` |
| `file.pruneEmptyParents` (`provider.go:2523`) | ⚠️ | removes the parents that a removal empties, and a link to a directory along with them |
| `file.symlink` (`provider.go:2369`), `readback.Entry.AsRecorded` | ⚠️ | count a link's path from the directory in the target's path, not from the one that holds the link |
| layer journey, step 3.3 (`scenario_layer_journey_test.go:1125`) | ⚠️ | asserts that the old links remain (#845) |

## 4. Requirements

### Requirement 1: deploy removes what it stops planning

`deploy.BuildGraphs` compares the record the deploy replaces with the plan. A *departure* is an entry whose target the plan doesn't name. The reason doesn't matter: the source left its layer, the user unset the layer, or the deploy leaves out the source's segment. For each departure that stands as writ made it, by `readback.Entry.AsRecorded`, the plan holds one `file.remove`. Each removal does the following:

1. Claims the kind writ placed, so it refuses a file that changes kind after planning.
2. Tolerates a file that's already gone.
3. Archives the file to the recovery site.
4. Prunes the directories it empties, up to the target root or to a directory the plan places a file under. It stops at a link to a directory, and leaves the link.
5. Runs before the directories and links of its target root, so a file can become a directory of the same name.

A removal joins the graph of its recorded target root, whatever name the record gives the scope. A target root with departures and no files gets a graph of removals alone. Deploy doesn't take a file for an occupant if it reaches the file only through a link the same graph removes.

Deploy leaves a departure that isn't as writ made it, and reports it. It does the same with one that stands past a link that no run follows, which is an absolute link or one that leads out of the target root. Under `--allow-dirty`, it also leaves one whose source is in its layer's working tree and not in the pinned commit, because the plan comes from that commit. A failed removal fails its scope, which unwinds as it does for a failed link.

### Requirement 2: a lifetime refers to the runs that made what stands

Each run in `cli.Lifetime` records its scope. The lifetime that a deploy writes refers to these runs, and copies no entry:

1. The runs of the deploy itself.
2. The previous runs of a scope that the deploy ran and failed, ahead of the failed run.
3. The previous run that made a file the deploy leaves until the user commits its source. The reference names the file.

`readback.Fold` takes from a run the files that its reference names, or the whole run when it names none.

### Requirement 3: deploy says what it does

Deploy lists the files it removes and the files it leaves, with the reason, and its summary counts the removals. Under `--conflict=skip`, it names each target it leaves. `--dry-run` shows each removal in the plan. When a scope fails, deploy names each file it no longer deploys that still stands, and says that the user can delete it.

### Requirement 4: the words

5.1 and its status file state the rules, what each command does with a file whose source left its layer, what a lifetime refers to, and what `--conflict=skip` leaves. The documents of the [file provider](../../architecture/3.5.4-file-provider.md) and the [encryption provider](../../architecture/3.5.13-encryption-provider.md), the guides to [managing environments](../../guides/writ/manage-environments.md) and [repositories](../../guides/writ/repositories.md), and the help of `deploy` and `repo unset` agree with it. So do the [system model](../../architecture/1-system-model.md), the design of [graphs and traces](../../architecture/5-graph-trace-integrity.md) and the [command-line design](../../architecture/10-command-line-interface.md), where they say what `deploy` does and what `reconcile` reads.

### Requirement 5: a run records the digest of a secret it decrypts

`DecryptSopsFile` claims its destination as its product, as `file.write_text` does, so the run's trace records the file's digest. The trace is a 0600 file, and it already records the digest of a secret that's also a template.

### Requirement 6: deploy refuses while it can't read a registered layer

When the folder that a registration names is missing or unreadable, deploy refuses before it plans, and names the layer and the folder. It would otherwise take the layer for one the user unset, and remove its files. With no layer registered at all, deploy refuses as on develop, and `writ decommission` removes the files.

### Requirement 7: the root of a run is its target root

`deploy.runRootFor` returns the scope's target root. Writ then archives what it removes or replaces under the home, wherever the layers lie. Design 2.4 confines the Home graph to `$HOME`, and says that a link to a source outside it works ("[Confinement and Source Reachability](../../architecture/2.4-hermeticity-guarantees.md#confinement-and-source-reachability)"). Design 4.5 anchors the root of the graph at the target, and uses it for writes alone ([section 5](../../architecture/4.5-fsroot-variants.md#5-why-the-unsandboxed-variants-go)). Two other texts name a wider root, and neither governs deploy:

1. A note in the scenario plan, [writ-deploy-scenario.md](../writ-deploy-scenario.md), has the root span the layers too. The note is of 2026-08-08, older than 4.5, and this change corrects it.
2. The ruling of 2026-10-02 on [#597](https://github.com/NobleFactor/devlore-cli/issues/597) confines "each adopt run" to the directory that holds both the scope's root and the layer. An adoption writes into the layer, and a deploy doesn't.

A run still reads the source of a template or a secret, so its root has to hold that source: the layer's snapshot, in writ's cache. The cache is in the home by default. When it's elsewhere, the root widens to hold it, as on develop. [#846](https://github.com/NobleFactor/devlore-cli/issues/846) moves the snapshots out of the cache, and named roots (#597) end the widening.

On Windows, the narrower root needs one more step. Windows has one kind of link for files and one for directories, and can't follow a link for files to a directory. Go's `os.Root` makes the kind for directories only when the root can reach the directory, so a link to a directory in a layer outside the home would lead nowhere. `fsroot` makes that link with `os.Symlink`, once it has found the link's own directory inside the root. Design 4.5 states the rule. CI's Windows jobs found the defect on 2026-12-23, on the eighth commit.

### Requirement 8: `skip` leaves only what isn't writ's

The `--conflict` policy decides only about a target with something in its way that isn't as writ made it. An update in place isn't a conflict ([step 49](../extract-starlark-from-op/phase-8/steps/49-conflict-policy-enforcement.md)). Under `skip`, deploy does the following:

1. Updates writ's own unmodified files, as it does by default.
2. Leaves a target out of its plan when something else stands there, or stands where the target's directory goes. No run touches what stands there, and the record doesn't hold the target.
3. Keeps in its plan a link that already is the one it would make, and records it.

What's in the way is the same under every policy. The contract of [#822](https://github.com/NobleFactor/devlore-cli/issues/822) says:

```text
What the occupant is — a file, a directory, a live link, a dangling link — does
not enter into it. "It exists" is the whole test.
```

The directory that a file goes into is a target too. So a link at that directory's path is in the way, also when it leads to a directory. `skip` leaves out the files that go into it. `stop` refuses and names the link, where develop archives it and says nothing (#831). `replace` archives it, as on develop. A link higher up the path isn't at a target, and the run follows it if it can. A run stays inside its root, so it follows no absolute link, and none that leads out of the root.

Every run replaces what it meets at a target, because the policy has decided before the run starts.

### Requirement 9: a link leads to its source, wherever its directory is

The file provider stores a link's path relative to the real path of the directory that holds the link. The target's path can name that directory another way, through a link in the home, or through a home that's itself a link. `fsroot.Endpoint` counts the path. `fsroot.LeadsTo` judges whether a link leads to its source, both for the file provider and for `readback.Entry.AsRecorded`, and vouches for nothing in a directory outside the root. In an ordinary home, nothing changes for a link in an ordinary directory.

A link that stopped leading to its source because the user moved its directory is then no longer as writ made it. `reconcile` calls it `changed`, and deploy treats it like any other file the user changed.

### Requirement 10: `reconcile` calls a link to a directory `linked`

`reconcile.classifyLink` asks whether the link leads to something, and no longer reads what it leads to. It read the content to compare it with a recorded digest, and the record holds none for the source of a link: in 5.1, `stale` is a copy's word.

## 5. Implementation Phases

### Phase 1: The plan

- [x] This document, after the Owner's approval of 2026-12-22.

### Phase 2: The record

- [x] Requirement 2, with test rows 5 and 6.

### Phase 3: Deploy

- [x] Requirements 1, 3, 5, 6 and 7, with test rows 1 to 14 and 29.
- [x] The names `Home` and `System` for the scopes deploy records (#1257), with test row 16.
- [x] Requirement 8 (#831, #1262), with test rows 12, 17 to 21, 27 and 28.
- [x] Requirements 9 and 10, and the rules on links to directories in Requirement 1 (#1263, #1264, #1265), with test rows 22 to 27.

### Phase 4: The scenario

- [x] Step 3.3 asserts that the redeploy leaves no dangling link, and steps 3.4 and 3.5 that the record names none of the links it removed (test row 15).

### Phase 5: The words

- [x] Requirement 4.

### Phase 6: Gates

- [x] On 2026-12-23, on a Mac, `make test` and `make test-scenario` pass on the finished change, and `make vet-all`, `make build-all` and `make lint-all` pass for Linux, macOS and Windows. Lint ran with golangci-lint 2.14.0, not the pinned 2.15.0.
- [x] The Owner ruled on 2026-12-22 that the scenario jobs in CI replace the runs by hand on the two virtual machines. Those runs stay available for when someone judges them necessary.

The pull request shows CI's result for each commit. CI runs `make check` in full, with golangci-lint 2.15.0, and test row 15 on Linux, macOS and Windows, on both processor types of each.

### Phase 7: Recovery and closure

The Owner does the first three steps once per machine, in this order. On the Owner's Mac, each `writ deploy` takes `--conflict=skip`, because the default policy refuses four system files there. That lasts until the System scope can deploy (#1253).

- [ ] Survey the home folder for dead links into the layers, and delete what the survey lists. The survey itself changes nothing. It walks the whole home folder, `~/Library` included, and skips `~/.devlore`, where writ archives what it removes:

  ```bash
  find "$HOME" -path "$HOME/.devlore" -prune -o \
    -type l -lname '*devlore/writ/repos/*' ! -exec test -e {} ';' -print
  ```

  It finds a link that an earlier deploy dropped from the record, and one that `--conflict=skip` left dead (#1262). The deploy of the third step makes again each link that a layer still ships. The survey misses a dropped link whose source still exists. If a deploy plans its target again, `stop` refuses that link. `skip` records it if it's the link the deploy would make, and names it if not.
- [ ] Run `writ deploy --dry-run`, and read which files the deploy would remove. Delete by hand each system file among them, because a Mac gives writ no place to archive one.
- [ ] Deploy. Each run then records its scope (section 7).
- [ ] After the next file leaves a layer or moves to another, one deploy brings the Owner's Mac into line, and `writ reconcile` exits 0.

## 6. Test Plan

Each row names its test and the defect that turns it red. The new tests cover deploy, the record, and the code that the commands share. An existing test of `adopt` gains one assertion (row 16). Each test in `departure_integration_test.go` and `occupant_integration_test.go` deploys from a layer that's a git repository outside the home, except the adoption in row 6, whose layer is inside it.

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
| 12 | A file becomes a directory of the same name, with a file at any depth, whatever name the record gives the scope, and under `stop` and `skip`: the deploy succeeds, changes nothing in the layer, and gives the directory its usual mode | `TestExecute_ADepartedLinkGivesWayToADirectory`, `TestBuildGraphs_RemovesWhatTheNewDeploymentLacks` | integration, deploy and plan | a removal gets a graph apart from the files under its root, deploy takes the new file for an occupant, or a write follows the old link into the layer |
| 13 | A deploy under `stop` accepts the secret it decrypted | `TestExecute_RedeploysOverItsOwnCopy` | integration, deploy | the trace holds no digest |
| 14 | A directory that a new file goes into keeps its mode when the only file in it leaves | `TestExecute_KeepsADirectoryThePlanNeeds` | integration, deploy | the deploy removes the directory and makes it again |
| 15 | The layer journey, steps 3.3 to 3.5: after the move, the redeploy leaves no dangling link, and the record names none of the links it removed | `TestWritLayerJourneyScenario_Part3_Move` | scenario, on six platforms in CI | the old links remain, on disk or in the record |
| 16 | A deploy and an adoption both record the scope as `Home`, and an adoption records its target root | `TestBuildGraphs_RemovesWhatTheNewDeploymentLacks`, `TestAdopt_LeavesADeploymentRecord` | integration, plan; integration, `adopt` | one of them records `home`, or the adoption records another root |
| 17 | Under `skip`, a deploy re-points a link whose source moved, and renders a changed template again. A deploy under `stop` then accepts both | `TestExecute_SkipUpdatesWritsOwnFiles` | integration, deploy | the deploy leaves writ's own old file |
| 18 | Under `skip`, a deploy leaves the user's file where a link, a template or a secret goes, and one that took the place of writ's own. The record doesn't hold it, a deploy under `stop` refuses over it, and no deploy removes it when its source leaves | `TestExecute_SkipLeavesTheUsersFiles` | integration, deploy | the run overwrites the file, or the record claims it |
| 19 | The user has a file where a file's directory goes, or a link, whatever it leads to. `stop` refuses and names it once, `skip` leaves it alone and leaves out the files that go there, and `replace` archives it and makes the directory. Under the last two, the deploy places its other file | `TestExecute_EachPolicyWhereADirectoryGoes` | integration, deploy | a policy replaces the user's link and says nothing, places a file through it, or fails the scope |
| 20 | Under `skip`, a scope with something in the way of every target doesn't run, and the deploy names each target | `TestExecute_SkipLeavesAScopeAlone` | integration, deploy | the scope runs, or the deploy doesn't name the target |
| 21 | Under `skip`, a link that already is the one the deploy would make enters the record, and a link to a template doesn't, because the deploy would make a copy there | `TestExecute_SkipRecordsTheLinkItWouldMake` | integration, deploy | the deploy takes the first link for an occupant, or the second for its own |
| 22 | The user moves a directory that writ made and links it back, and then the files in it lose their sources. Deploy removes each one that it can reach and that stands as writ made it, reports the rest, and keeps the user's link | `TestExecute_KeepsTheUsersLinkToADirectory` | integration, deploy | the removal deletes the user's link, or fails the scope past an absolute link |
| 23 | Pruning removes the directories that a removal empties, and stops at a link to a directory, also in `writ decommission --prune` | `TestRemove_PruneKeepsALinkToADirectory`, `TestExecute_PruneKeepsTheUsersLink` | unit, file provider; integration, `decommission` | pruning deletes the link |
| 24 | A link placed through a linked directory leads to its source, however deep the two directories sit, and a second call changes nothing. The record vouches for such a link only while it leads to its source | `TestLink_ThroughALinkedDirectory`, `TestAsRecorded_LinkInALinkedDirectory`, `TestEndpoint`, `TestEndpoint_OutsideTheRoot` | unit, file provider, `readback` and `fsroot` | the path counts from the directory in the target's path |
| 25 | Under `stop`, writ's link in a real directory that lies below a linked one, as `/etc/paths.d` does on a Mac, leads to the layer's file, and the next deploy accepts it | `TestExecute_PlacesFilesBelowALinkedSystemDirectory` | integration, deploy | the link leads nowhere, or `stop` refuses it |
| 26 | `reconcile` calls a link to a directory `linked`, and `dangling` once nothing is there | `TestBuildReport_LinksToDirectories` | integration, `reconcile` | it calls both links `dangling` |
| 27 | A deploy follows the user's link when it stands higher up a file's path, and writ's own link there leads to the layer's file, though the user's directory sits deeper. An absolute link there is in the way, and the deploy that refuses over it places nothing | `TestExecute_ALinkAboveAFilesDirectory` | integration, deploy | writ's link leads nowhere, or the deploy takes a link that the run can follow for an occupant |
| 28 | A deploy places files in a home that the user reaches through a link at another depth. Its links lead to the layer's files, and the user's link stays | `TestExecute_AHomeThatIsALink` | integration, deploy | the deploy takes the home itself for an occupant, counts a path from the user's link, or replaces that link, as develop does when a layer lies outside the home |
| 29 | A link to a directory leads there wherever the directory lies, and no link goes in a directory outside the root | `TestSymlink_LeadsToADirectory`, `TestSymlink_StaysInTheRoot` | unit, `fsroot` | on Windows, the link is of the kind for files, and the system can't follow it to a directory |

All of them pass on 2026-12-23 on a Mac, and CI runs them on Linux, macOS and Windows. Row 29 can fail only on Windows, because the other systems have one kind of link. There, row 26 failed on the eighth commit, which lacked the fix. On the code of develop, 13 of the 15 tests in `departure_integration_test.go` fail, all 8 in `occupant_integration_test.go`, and all 4 new tests of the file provider, `decommission` and `reconcile`. The other two tests of deploy guard what develop does right: `TestExecute_LeavesALinkTheUserRepointed` and `TestExecute_LeavesAnEditedCopy`. In copies of the change with its rules taken out one at a time, the tests of rows 5, 6, 8 to 12, and 17 to 28 failed, each for its own rule.

These cases ran once by hand on 2026-12-22, on a Mac, with the built program and three layers outside the home:

1. `writ repo unset team`, then a deploy: it removed the layer's two files, and `reconcile` exited 0.
2. A deploy while the team layer's folder was missing: it refused, named the layer and the folder, and removed nothing. With the folder back, it deployed.
3. A deploy with no layer registered: it refused, and `writ decommission common` removed the files.
4. A template that changed and a link whose source left, with writ's cache outside the home: the deploy succeeded, and archived in the folder that holds the cache and the home. With that folder closed to writing, the scope failed, and deploy named the link that still stood.
5. A system file that left its layer: the System scope failed, because a Mac mounts `/` read-only. Deploy named the file, and the Home scope deployed.

On 2026-12-23, one more case copied the state of the Owner's Mac, with both built programs and a system file in the way. A build of develop deployed under `--conflict=skip`, and deployed again after one source moved to the base layer and another left. Both links were dead after that, and `reconcile` exited 1 after each deploy. The changed build then took over the record:

1. Its first deploy named the system file and the link whose source had moved, and left both.
2. Its next deploy, with both dead links deleted by hand, made the link to the moved source.
3. After another source moved and another left, one deploy re-pointed the first link and removed the second.

`reconcile` exited 0 after each of the three.

No test covers these cases:

1. A file that replaces a directory of the same name. Pre-flight refuses it under `stop`, as on develop.
2. A layer whose commit holds nothing in a scope, while the scope's directory stays in the working tree, as an `rm` of its last file leaves it. The deploy fails before it plans, as on develop, and [#819](https://github.com/NobleFactor/devlore-cli/issues/819) covers it.
3. A scope that fails after a removal emptied a directory. By its code, the recovery site makes the directory again with mode 0755, whatever mode it had.
4. A deploy that plans no file and no removal. By its code, `deploy.Execute` then writes no lifetime, so the entry of a changed or missing file stays in the record until a deploy writes one.
5. A departure in a folder mounted from another filesystem. The archive is a rename, so the removal fails (#1260).
6. Rows 9, 11 and 14, and the deploy test of row 5, on Windows, where a directory has no mode bits.
7. A file that appears at a target after deploy made its plan. By its code, the run archives the file and places writ's own, under every policy. A secret is the exception: the encryption provider writes over the file and archives nothing (#495).
8. A deploy that someone ends with Ctrl-C. As on develop, no program catches the signal, so nothing rolls back, and a scope that hadn't finished can leave the record. The Owner ruled on 2026-12-23 that any exit rolls back all changes, "as if the operation never occurred." [#1266](https://github.com/NobleFactor/devlore-cli/issues/1266) carries that rule and follows this change. By that rule, a scope that succeeded also rolls back when another one fails, where this change keeps the record of each.

## 7. Migration Path

No code reads an older format. Each run in the lifetime document gains a key, `scope`, and a reference to some files of a run gains another, `targets`. A run that a build of develop recorded has neither, and the document reads without conversion.

One limit follows, on the first deploy with this change alone. If a scope fails, its older runs name no scope, so the lifetime doesn't keep them, and the next deploy under `stop` refuses writ's own links, as on develop. The dry run of phase 7 shows one cause in time, a system file that writ can't remove. If a scope fails anyway, one deploy with `--conflict=replace` records the links again. It archives nothing, because the links stand as writ would make them. On the Owner's Mac, that deploy would also try to replace the four system files. The way out there is `--conflict=skip`, which records the links again too, and leaves those files.

The failed deploy names each file it left in place, and the Owner deletes those files by hand. No later deploy names them again, and neither does `reconcile`. The survey of phase 7 finds only dead links under the home.

Four runs on 2026-12-23, each over a record that a build of develop wrote, showed the refusal, both ways out, and a first deploy after a dry run.

On 2026-12-22 a build of develop deployed three layers, which it recorded under the scope name `home`. The personal layer then moved its files and turned one into a directory, and the changed build deployed over that record. It refused nothing, placed 36 links, removed 18, and left none dangling. `reconcile` reported all 36 as linked, and the layer kept its own files.

On the Owner's Mac, the first deploy with this change takes `--conflict=skip`, and does the following:

1. Updates each link that the current lifetime holds, if it stands as writ made it.
2. Removes each file that lifetime holds and the plan doesn't name, if it stands as writ made it, and lists it.
3. Leaves the four system files alone, names them, and stops recording them. The replaced record can hold them as links that writ made, because develop records what `skip` leaves (#1262). They're files, so deploy doesn't take them for writ's own.
4. Records the scope as `Home`. The record it replaces names it in lower case, which changes nothing: a removal joins the graph of its target root.

That deploy can't repair a link that an earlier deploy dropped from the record, or one that an earlier deploy under `skip` left dead and recorded with its new source. The survey of phase 7 finds both kinds, so it comes first.

A link that a build of develop placed through a linked directory, or in a home that's itself a link, can lead nowhere. With this change, the record no longer vouches for it: `reconcile` calls it `changed`, `stop` refuses it, and `skip` leaves it and names it. Delete it by hand, and the next deploy makes a good one. The same goes for some links that work. Fedora's atomic desktops link `/home` to `/var/home`, and `/opt` to `/var/opt`. There, a link that develop placed in the home to a layer below `/opt` works only because both directories moved together. On 2026-12-23, no file that writ placed in the home on the Owner's Mac stood below a linked directory.

Two more limits concern a copy, which is a rendered template or a decrypted secret. On 2026-12-23, neither the base layer nor the personal layer of the Owner's Mac held a source for one:

1. A record that develop wrote under `skip` can hold a copy that the user made. The first deploy with this change takes that copy for writ's own, so it replaces the copy, or removes it if its source left the layer.
2. A secret that develop decrypted has no digest in its record. `stop` refuses to replace it, as on develop. `skip` leaves it, and so does a deploy that stops planning it. One deploy with `--conflict=replace` records its digest.

## 8. Files to Create/Modify

| File | Action | Purpose |
| --- | --- | --- |
| `docs/plans/fix/960-deploy-removes-what-it-drops.md` | Create | This plan |
| `cmd/writ/writ/deploy/departure.go` | Create | Requirement 1: departures and their removals |
| `cmd/writ/writ/deploy/occupant.go` | Create | Requirement 8: what stands in a target's way |
| `cmd/writ/writ/deploy/plan.go`, `deploy.go`, `report.go` | Modify | Requirements 1, 2, 3, 7 and 8, and the names `Home` and `System` (#1257) |
| `cmd/internal/cli/lifetime.go` and its test | Modify | Requirement 2; rows 5 and 6 |
| `cmd/writ/writ/readback/readback.go` and `as_recorded_test.go` | Modify | Requirement 2: the fold takes the files a reference names. Requirement 9: `AsRecorded`; row 24 |
| `pkg/fsroot/fsroot.go` | Modify | Requirement 9: `Endpoint` and `LeadsTo`. Requirement 7: `Symlink` |
| `pkg/fsroot/symlink_windows.go`, `symlink_unix.go` | Create | Requirement 7: the kind of a link on Windows |
| `pkg/fsroot/follow_test.go`, `symlink_test.go` | Create | Rows 24 and 29 |
| `pkg/op/provider/file/provider.go` | Modify | Requirement 1: pruning stops at a link. Requirement 9: a link's path |
| `pkg/op/provider/file/linked_directory_test.go` | Create | Rows 23 and 24 |
| `cmd/writ/writ/reconcile/reconcile.go` and its test | Modify | Requirement 10; row 26 |
| `cmd/writ/writ/decommission/decommission_integration_test.go` | Modify | Row 23 |
| `cmd/writ/writ/adopt/batch.go`, `decommission/decommission.go`, `upgrade/upgrade.go` | Modify | Requirement 2: each run records its scope; the names of the scopes in `decommission` (#1257) |
| `cmd/writ/writ/config.go` | Modify | Requirement 6 |
| `cmd/writ/writ/config_test.go` | Create | Row 10 |
| `pkg/op/provider/encryption/provider.go` | Modify | Requirement 5 |
| `cmd/writ/writ/commands.go`, `repo_cmd.go` | Modify | Requirement 4: the help of `deploy` and `repo unset` |
| `cmd/writ/writ/deploy/departure_integration_test.go`, `departure_plan_test.go` | Create | Rows 1 to 9, 11 to 14, 16 and 22 |
| `cmd/writ/writ/deploy/occupant_integration_test.go` | Create | Rows 17 to 21, 25, 27 and 28 |
| `cmd/writ/writ/deploy/manifest_matrix_test.go` | Modify | `BuildGraphs` takes the replaced record |
| `cmd/internal/cli/workflow.go`, `docs/guides/writ/graphs-and-traces.md` | Modify | The help and the guide show `--scope Home` (#1257) |
| `cmd/writ/writ/reconcile/report.go`, `pkg/op/origin.go`, `pkg/op/provider/plan/provider.go` | Modify | Comments that name the scopes (#1257) |
| `cmd/writ/writ/adopt/adopt_integration_test.go`, and the tests that name a scope | Modify | Row 16, and the names in the tests (#1257) |
| `cmd/writ/scenario_layer_journey_test.go` | Modify | Row 15 |
| `docs/architecture/5.1-reconciliation.md` and `3.5.4-file-provider.md`, each with its status file, and `3.5.13-encryption-provider.md` | Modify | Requirement 4 |
| `docs/architecture/4.5-fsroot-variants.md` and its status file | Modify | Requirement 7: the kind of a link on Windows |
| `docs/architecture/1-system-model.md`, `5-graph-trace-integrity.md`, `10-command-line-interface.md` | Modify | Requirement 4: what `deploy` removes, and that `reconcile` reads the current lifetime's runs |
| `docs/guides/writ/manage-environments.md`, `repositories.md` | Modify | Requirement 4 |
| `docs/plans/writ-deploy-scenario.md` | Modify | Requirement 7: its note on the root |

## 9. Related Documents

- [#495](https://github.com/NobleFactor/devlore-cli/issues/495): the encryption provider writes past the `--conflict` policy; deploy now decides before the run, and the gap remains for other callers
- [822-mkdir-obeys-conflict.md](822-mkdir-obeys-conflict.md): the contract of the `--conflict` policies, and what each does where a directory goes
- [#842](https://github.com/NobleFactor/devlore-cli/issues/842): what deploy says under each policy; this change names the targets that `skip` leaves
- [#1253](https://github.com/NobleFactor/devlore-cli/issues/1253): the system files writ refused, which this change doesn't clear, and what the System scope waits for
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

The Developer made nine decisions while building the change:

1. **A run's trace holds the digest of each secret it decrypts.** Writ distinguishes its own secret from an edited one by that digest, so the first approved choice depends on it. The trace is a 0600 file, and it already held the digest of a secret that's also a template.
2. **A file can become a directory of the same name in one deploy.** On develop, deploy reaches the new file through the old link and refuses to run under `stop`. The deploy removes that link first, so nothing occupies the path.
3. **A failed removal fails its scope.** The executor unwinds a scope when one of its units fails, as it does for a failed link. The scope keeps its previous runs, so the next deploy tries again. An earlier version of this change left a file it couldn't archive, and reported success. Requirement 7 made that rule unnecessary for a home whose layers lie elsewhere, and #1260 covers what still fails.
4. **A reference to a run can name some of its files.** To keep one file, a lifetime needs the run that made it, and not the other files of that run, which later deploys may have removed. The reference therefore names the files it's for. It copies no entry, as ruling 3 requires.
5. **A run never skips a target.** Under `skip`, the plan leaves the target out instead. A run that skips a target still succeeds there, and the record holds whatever succeeded, so it would claim the user's file. The cost is small: the run archives and replaces a file that appears at a target after deploy made its plan, as under `stop`.
6. **A link's path counts from the directory that holds it.** The alternative was to refuse to place anything below a link. That would leave out every system file below `/etc` on a Mac. The fix is in the file provider, so it covers `adopt` too.
7. **What stands past a link that no run follows counts as changed by the user.** The alternative was to plan its removal, which fails the scope on every deploy until the user moves the directory back.
8. **`reconcile` compares nothing behind a link.** The record never held a digest to compare with, so the comparison couldn't run. The read it needed is what failed on a directory.
9. **On Windows, `fsroot` makes a link to a directory by path.** Go offers no call that makes the kind for directories through a root that can't reach the directory. The alternative was a wider root for the run, which would put writ's archive outside the home again. The permission enforcement of `fsroot` already works by path on Windows.
