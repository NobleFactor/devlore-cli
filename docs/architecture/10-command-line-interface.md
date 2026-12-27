# Command Line Interface — One Convention, Every App

> **Status:** design, begun 2026-08-28. The four programs in scope (§2) implement its output model, its flags, its exit codes and its help. It specifies the command-line surface that each presents: the command grammar, the flag set, and most of all, where output goes. Companion: [`10-command-line-interface.status.md`](10-command-line-interface.status.md). Epic: [#740](https://github.com/NobleFactor/devlore-cli/issues/740).
>
> **Relationship to the neighbors.** [`configuration.md`](configuration.md) owns how a program declares, discovers and rolls up settings; this document owns only the *flag* end of that precedence chain. [`6.3-command-execution.md`](6.3-command-execution.md) owns the form of a command that a program *runs*; this document owns the form of a command a *user* runs. [`2.8-eventing-infrastructure.md`](2.8-eventing-infrastructure.md) owns the narration/event/diagnostic stream split inside the engine; this document owns where those streams land on a terminal.

## Thesis

**A result goes to stdout. Narration goes to stderr. Documents go to the execution store. One shared flag
set decides how each is rendered and where the store lives, and no command invents its own.**

The mechanism is [`cmd/internal/cli/output.go`](../../cmd/internal/cli/output.go). It binds `--filter`, `--jq`, `--output` and `--store` on every program's root, and composes a `result.Pipeline` of filter, formatter, and sink. Before this document, nothing said that using it was mandatory, and forty-five of forty-six commands improvised.

## 1. What this governs

*(Titled for what it does rather than "Scope", because a **scope** is now a named execution context --
`Home`, `System`, `ProgramFiles` -- and one document should not spend the word twice. See §4.)*

This document governs four binaries -- `devlore-test`, `lore`, `star`, and `writ`. They **use the same common flag set**, in full: every flag in §4 is available on every command of all four.

It follows [clig.dev](https://clig.dev) except where it says otherwise, and §16 states each divergence with its reason.

Three principles, in priority order:

1. **Consistency across the suite beats local convenience.** A user who learns `--output` in `lore` must find
   it means the same thing in `writ`. A command with a good reason to differ still does not.
2. **Machine-readable by default, human-readable by choice.** Output is data first; the rendering is a flag.
3. **The convention is code, not prose.** A rule that lives only in a document drifts. Every rule in §5–§7 has a test in §14, and a rule that nobody can test is a preference, not a rule.

## 2. The suite

| Binary | Audience | Owns | In scope |
| --- | --- | --- | --- |
| `devlore-test` | developer | the graph test harness: plan, execute, verify | **yes** |
| `lore` | user | package deployment, manifests, receipts | **yes** |
| `star` | user | Starlark tooling: lint, complexity, codegen | **yes** |
| `writ` | user | dotfile/layer deployment, secrets, adoption | **yes** |
| `devlore-docs` | developer | generates `docs/cli/**` from the command tree | not yet |
| `devlore-index` | developer | knowledge index maintenance | not yet |
| `devlore-inventory` | developer | provider inventory generation | not yet |

Developer tooling is held to the same convention. A harness whose output is inconsistent costs the same
confusion as a shipped command, and `devlore-test` is the proof: its three output streams were wired to the
wrong artifacts for months without anyone noticing ([#738](https://github.com/NobleFactor/devlore-cli/issues/738)).

**Ruled 2026-08-31: membership is about infrastructure, not about shipping.** An in-scope program builds its command tree the way every other in-scope program does: it takes its root from [NewRootCmd], which binds the common set, and its exit codes and store from `cmd/internal/cli`. `devlore-test` is subject to this whether or not anybody ever ships it, and that question doesn't enter into it.

The reason is not symmetry. A program that assembles its own root inherits nothing later: the help wrapping
of [#755](https://github.com/NobleFactor/devlore-cli/issues/755) reached `lore` and `writ` and not
`devlore-test`, because `devlore-test` constructs a `cobra.Command` directly. Nobody decided to exclude it;
it was excluded by a construction choice made elsewhere, and discovered by measurement afterwards. Every
future repair in `cmd/internal/cli` has the same reach and the same silence.

**Ruled 2026-09-02: the shared root's commands are one set, and a program's additions attach beside them.**
`config`, `man`, `self`, `version` and `workflow` come from [NewRootCmd], identical on all four programs. A program with
commands of its own under one of those names attaches them beneath the shared command -- `star config show`
and `star config sync` sit beside `get` and `set` -- and there is never a second command carrying a shared
name. What a program needs at install time rides `RootConfig` hooks (star's extensions), not a private
`self`. A program's own documentation stays its own: `star docs starlark` is star's authoring guide, and no
other program has one. The rulings and the collisions they resolved are in
[743-star-adoption.md](../plans/feature/743-star-adoption.md).

### The installers

Two scripts put the suite on a machine that has none of it, and each runs with what ships with its operating system.
Neither serves the other's platform ([#1032](https://github.com/NobleFactor/devlore-cli/issues/1032)). Both fetch a
release's archive, verify it against the release's checksums file before anything is extracted, and install nothing
they cannot verify ([#1002](https://github.com/NobleFactor/devlore-cli/issues/1002)); both hand each program to its own
`self install`, the one installer the suite has ([#798](https://github.com/NobleFactor/devlore-cli/issues/798), ruling
1); both register the layers they are given and never ask. Both download into a directory of their own under the
user's temporary directory and remove it however they end, installed or refused
([#958](https://github.com/NobleFactor/devlore-cli/issues/958)); both suites check it after every run
([#1051](https://github.com/NobleFactor/devlore-cli/issues/1051)).

- **`install.sh`, on Linux and macOS,** runs as `curl ... | bash -s -- <options>`, with nothing beside it. On macOS it
  runs with what ships there: `/bin/bash` 3.2 and macOS's own tools, bsdtar, BSD grep, sed and awk, shasum and curl;
  nothing it does needs a newer bash, a GNU tool or GNU `getopt`. The owner, 2026-10-09: "How many times must I say
  that install.sh MUST run with what ships with macOS?!" On Linux it runs with the distribution's bash and core tools,
  and curl, which it names when missing. It sources nothing: it narrates and traps with copies of Declare-BashScript's
  functions, made by hand from the helper as it is today and made again by hand when it needs a newer one, and carries
  none of the helper's checks for bash 5.3 or GNU `getopt`
  ([#1037](https://github.com/NobleFactor/devlore-cli/issues/1037)). Its status for each cause is the helper's, from
  the set in § 9. It takes `--prefix`, `--base`, `--team` and `--personal` as `--option value` or as
  `--option=value`, in a few lines that run on bash 3.2, and refuses by name one given last with no value
  ([#1038](https://github.com/NobleFactor/devlore-cli/issues/1038)).
- **`install.ps1`, on Windows,** runs with what ships there: Windows PowerShell 5.1, and PowerShell 7 alike, in one
  code path. Ruled 2026-09-24, reversing #798's third ruling, which had it install PowerShell 7 first: the installer
  uses what is known to be on the box, Windows PowerShell 5.1, and installs nothing but devlore
  ([948-install-ps1-is-published-beside.md](../plans/feature/948-install-ps1-is-published-beside.md)).
  It speaks and fails as the PowerShell style guide's section 7 says
  ([#1044](https://github.com/NobleFactor/devlore-cli/issues/1044)): what it is doing on the verbose stream, a warning
  on the warning stream, its results (the usage, the summary, the PATH advice and the next steps) on the output
  stream, and nothing on the information stream or the host. A failure is an error record of its own, with an id and
  a category, reported under its caller's error action, and the program it runs reads a closed standard input. Two
  departures from the guide's example, each measured: the catch is a function's, `Install-DevLore`, because under
  `irm | iex` the script has no `$PSCmdlet`, so an error names that function; and it has no exit code: a failure
  leaves the session open and returns, in every form, since under `irm | iex` `exit` would end the user's session
  ([#965](https://github.com/NobleFactor/devlore-cli/issues/965)) and a run as a file is not treated differently
  (ruled 2026-10-23, [#1161](https://github.com/NobleFactor/devlore-cli/issues/1161)). Under Windows PowerShell 5.1,
  the `Add-Type` that
  compiles its file-identity check leaves one empty directory with a random name in `TEMP`, a session: the .NET
  Framework compiler's, not the installer's, and nothing records whose it is. PowerShell 7 leaves none. It is not
  cleaned up; ruled 2026-10-21, "it sounds like powershell is unhygenic, not a litterbug"
  ([#1051](https://github.com/NobleFactor/devlore-cli/issues/1051)).

## 3. Command grammar

Commands are `<binary> <noun> <verb>` or `<binary> <verb>` where the noun is implied by the binary. `lore
manifest create` is noun-verb; `lore deploy` is a verb whose noun is the binary's whole subject.

- A subcommand group is a noun. It takes no action of its own and prints help when invoked bare.
- **A group refuses a verb it does not have.** `writ repo nosuchverb` is a usage error and exits 64
  (§9), as `writ nosuchverb` does. Printing help and exiting 0 would make a typo indistinguishable from
  success, and a retired verb silent about having moved.
- A leaf is a verb. It does exactly one thing.
- Names are lowercase, hyphenated when compound, never abbreviated (`decommission`, not `decom`).
- **A keyed registration is `set` and `unset`, on every program.** A key has exactly one value, so setting
  it again replaces the value rather than failing, and unsetting what is not set succeeds. `config set` and
  `config unset` are the precedent; `writ repo set` and `unset` follow it (#791, ruled 2026-09-04). `add`
  and `remove` are not spellings of these verbs.

This is the same rule the Starlark surface follows for `devlore.<noun>.<verb>`; the two trees are separate
namespaces with one naming convention.

**Refusing takes a pre-flight, because cobra cannot.** Its resolver checks unknown commands at the root and
nowhere else -- `legacyArgs` returns nil for anything with a parent -- and its executor abandons a command it
cannot run *before* validating arguments: `if !c.Runnable() { return flag.ErrHelp }` precedes `ValidateArgs`,
and `ErrHelp` becomes help and a nil error. Setting `Args` on a group makes this worse rather than better: the
resolver consults `legacyArgs` only when `Args == nil`, so a validator there disables the root's check and is
itself never reached. Giving a group a `RunE` would work and would break the rule above.

So each program validates before it executes, which is the order this specification assumes throughout: parse,
validate, run. [cli.ValidateCommandLine] resolves with cobra's own exported `Find`, refuses an operand standing
where a verb belongs using cobra's own `NoArgs`, and prints the refusal in cobra's own words with its
suggestions -- so a reader meets one message, whether the unknown verb was typed at the root or under a group
([#897](https://github.com/NobleFactor/devlore-cli/issues/897)).

### The lifecycle is named once

`lore` manages devlore packages; `writ` manages engineering environments. They run the same lifecycle over
different subjects, so they carry the same four verbs, and nothing else may be called by these names.

**The four operations are defined by what each does to the record** (ruled 2026-09-22,
[#913](https://github.com/NobleFactor/devlore-cli/issues/913)) -- the deployment's record of what is deployed,
the receipts the program leaves:

| Operation | Effect on the record |
| --- | --- |
| `deploy` | **replaces** it: the new deployment is the record; what the previous record held and this one does not is gone from it |
| `upgrade` | **updates** it: the same deployment, refreshed |
| `decommission` | **removes** it |
| `reconcile` | **restores** it: brings the system back to what the record says -- `git diff`, then one day a merge tool |

**Each deploy is one lifetime.** Its receipts stack and fold naturally -- the deploy, then the upgrades and
reconciliations that follow it -- and the record is that stack, watched ebb and flow until a later deploy replaces
it or a decommission removes it:

```text
  deploy ──┬── upgrade ── reconcile ── upgrade ── ... ──┬── deploy        (replaced: a new lifetime)
           │            one lifetime: receipts stack,   │
           │            the record is their fold        └── decommission  (removed)
```

A machine sees many lifetimes, one per deploy, and the store keeps them all; one will eventually want to prune
them. Pruning is housekeeping on the store, not a fifth verb: the four operations act on the current lifetime's
record, and pruning retires lifetimes that are no longer current. Not yet designed.

In the store a lifetime is `lifetimes/<id>.yaml`, and `lifetimes/current` names the current one; a lifetime is the
whole `writ deploy` invocation across the scopes it ran ([#922](https://github.com/NobleFactor/devlore-cli/issues/922);
[5.1](5.1-reconciliation.md) "The lifetime in the store").

**A lifetime keeps its snapshots** (ruled 2026-09-27, designed and not built;
[#847](https://github.com/NobleFactor/devlore-cli/issues/847), [plan](../plans/feature/847-kept-snapshots.md)).
Reconcile runs against the git ref that produced each entry, so the snapshot a deploy or an upgrade planned from
is kept as a worktree, pinned by a private ref, and links target it. Snapshots are writable; `writ reconcile`
always preserves an edit on a branch `retain/<host>/<date>` cut from the pinned commit, and restores the record
only when asked, by a command flag -- the one flag reconcile carries, an exception to Requirement 2 of #762.
Upgrade moves a layer's links to its new snapshot as well as refreshing copies, and live is retired: every layer is
pinned, whoever owns its clone (both ruled 2026-09-28). **The maintainer
owns every merge:** writ never merges, commits to, moves or pushes any branch but its own `retain/*` branches, so
every change that reaches HEAD, the default branch or main is a merge the maintainer makes by a pull request
([5.1](5.1-reconciliation.md), the kept-snapshots note).

The mechanics, per program:

| Verb | `lore` -- a package | `writ` -- an environment |
| --- | --- | --- |
| `deploy` | install the package's lifecycle pipelines | link, write, and create files under each scope; bare `writ deploy` deploys the implicit set, `common` ([#843](https://github.com/NobleFactor/devlore-cli/issues/843)) and one project per configured layer repository ([#850](https://github.com/NobleFactor/devlore-cli/issues/850)); remove each file of the replaced record that the deploy no longer places and that still stands as writ made it ([#960](https://github.com/NobleFactor/devlore-cli/issues/960); [5.1](5.1-reconciliation.md) "What deploy removes") |
| `reconcile` | compare the record against the live system: `linked`, `copied`, `absent`, `changed`, `dangling`, `stale` ([5.1](5.1-reconciliation.md)); exit 0 clean, 1 drifted, 66 never deployed | the same, per scope |
| `upgrade` | constrained re-deploy with drift attribution | the same |
| `decommission` | reverse traversal, receipts for the removals | the same |

**No program has a `status` command.** A program that reports on its subject's state calls that `reconcile`,
because the operation compares a record against reality -- what `git diff` answers, and one day what a merge
tool answers: restore a system from its current state back to its desired one.

**Reconcile reports and repairs.** The repair half is chartered, not built; until it lands, the report names
the repairing lifecycle command per finding. `writ reconcile` held the name until phase-8 step 47 renamed it
`writ status`, on the grounds that *"'Reconcile' promises mutation the command does not perform"*
([`writ-deploy-family.md:136`](../plans/extract-starlark-from-op/phase-8/writ-deploy-family.md)). That reason
lapses when the mutation is built, and the name returns with it
([#762](https://github.com/NobleFactor/devlore-cli/issues/762)).

**Reconcile is valid only after deployment.** Before it there's nothing to compare against, and the answer is a not-found error rather than an empty report. That lets an exit code carry information: never deployed, deployed and clean, and deployed and drifted are three different answers, and [5.1](5.1-reconciliation.md) already requires the first of them: "A store with no current deployment is a hard error, not a silent rescan." A script can branch on the three (ruled 2026-09-23, [#756](https://github.com/NobleFactor/devlore-cli/issues/756)), as it can on `git diff --exit-code`:

| Answer | Exit |
| --- | --- |
| never deployed: no current deployment to compare against, because nothing was deployed or it was decommissioned | `66`, `EX_NOINPUT` (§9) |
| deployed and clean: every entry is `linked` or `copied` | `0` |
| deployed and drifted: any entry is `absent`, `changed`, `dangling` or `stale` | `1`: the command ran, the answer is drift |

The report is rendered under every `--output` before the drifted exit, so a script gates on the code and reads
the report for the repair; under `-o none` the code is the result. The store's health findings are its
self-report, not drift, and leave the code at `0`. The code is assigned in `reconcile.BuildReport` and
`runReconcile`, never in `readback.Fold`, because deploy's pre-flight reads the same not-found as "nothing to
conflict with".

**`self install` borrows the verb, and not the model** (ruled 2026-09-23,
[#933](https://github.com/NobleFactor/devlore-cli/issues/933)). Every program carries `self install`, and it
keeps a record of its own: `share/<tool>/manifest.json`, the paths it placed and their hashes. That record is
**what the tool owns**, and an install **replaces** it -- the same word as `deploy` above, for the same
reason. Until #933 an install merely overwrote it: a file at a path the new install no longer wrote was left
on disk and dropped from the record in one operation, so `self uninstall`, which reads only the record, could
never reach it again. star's extensions moved under `devlore/` in
[#918](https://github.com/NobleFactor/devlore-cli/issues/918) and stranded 24 files exactly that way.

The retirement runs **after** the install rather than before it. Both orders reach the same state; this one
does not remove the running executable, which Windows refuses, and does not leave the tool absent when the
install that was to replace it fails partway. A file whose hash no longer matches the record is left and
reported, never deleted: it may be the operator's own edit, and it cannot be trusted either way.

**It is a manifest, not a trace** (ruled the same day). The verb is shared; none of the machinery above is. A
trace carries receipts that fold, lifetimes that can be pruned, and a reconciliation that can restore a system
because the graph behind it is replayable. A manifest is a list of paths and hashes written at the end of one
operation: it can answer *is this the file I wrote*, and it cannot answer *what would it take to get back
here*. `self install` has no lifetimes to prune and no fold to bound, and should not grow them -- a reader who
finds themselves reaching for `readback.Fold` here has the wrong record in mind.

### `self upgrade` installs a fetched build

**An upgrade is a `self install` of a fetched build** ([#947](https://github.com/NobleFactor/devlore-cli/issues/947)). `self upgrade` borrows the verb as `self install` does, and its effect on the record is that of an install, not that of `upgrade`: it fetches a published build and hands each program to that build's own `self install`, which **replaces** the program's manifest. Nothing of the lifetime model applies. The delegation is the installers' ruling, held here too: a program's own `self install` "is the one installer the suite has" ([#798](https://github.com/NobleFactor/devlore-cli/issues/798), Ruling 1), so the command fetches and delegates, and installs nothing by itself. Before that, the command fetched nothing: it ran the running binary's `self install` over itself.

**One run upgrades the suite** (ruled 2026-09-30, "1. all programs together"). The suite is every program a release
carries -- `lore`, `star` and `writ` -- that the prefix owns by its manifest, `share/<program>/manifest.json`, and the
program running the upgrade, whose binary sets the prefix. The manifest is what a program owns, so a binary of the
same name with no manifest is someone else's (`star` is also a tar archiver) and is left alone; a program the prefix
does not own is not added, and one an interrupted run left with a manifest and no binary is put back. Each program's
new binary is placed in `bin/` first and the program's `self install` runs from the unpacked build, so the child never
meets a running target, whatever build it is. The first failure stops the run and names its program; nothing is
rolled back, and running the command again finishes the job. When every program's binary is in place and its
manifest already names the release, nothing is downloaded and nothing changes. `devlore-test` is in no release, and
its `self upgrade` refuses.

**A running binary is replaced by a rename, never rewritten.** Linux refuses to write over a running executable,
macOS kills the next run of a signed binary rewritten in place, and Windows refuses to rewrite, delete or rename over
a running `.exe`. So every install, `self install` and `self upgrade` alike, writes the new binary to `bin/<name>.new`
(`bin/<name>.exe.new` on Windows) and renames it over the target. On Windows the running `.exe` is first renamed
aside to `<name>.exe.old`, which the manifest records, so a later install retires it once nothing runs it and
`self uninstall` reaches it. The fixed names keep a failed run idempotent.

**Two channels, and a build keeps its own** (ruled 2026-09-30: "in my mind we have two and main is not one. The two
are develop and release. we might talk about pre-release channels at some point."; and "a build keeps its own
channel. the channel is stamped into the binary explicitly. we must ensure that i can switch channels easily. a
possibility is providing configuration as an override."). `develop` is every build from `develop`, each a
pre-release. `release` is GitHub's latest release, `/releases/latest`, which GitHub serves only for a release whose
`prerelease` flag is false; with pre-releases switched on, it takes the release channel's pre-releases too, the
builds from `main` and `release/*` (ruled the same day: "we will use githubs prerelease flag to distinguish
prereleases from \"regular releases\""; and, of the switch, "it maps directly to what github offers. we should use
their word: --prerelease."). A release's channel is read from the `Ref:` line its body already carries:
`refs/heads/develop` is `develop`, and any other ref is `release`.

The channel is stamped into every binary beside its version, as `pkg/application.Channel` and `Prerelease`, by the
release workflow from the ref it builds, decided in the one step that also decides GitHub's `prerelease` flag, so the
two cannot disagree:

| Built from | Version | GitHub's `prerelease` | Channel | Takes pre-releases |
| --- | --- | --- | --- | --- |
| `develop` | `v0.1.0-dev.<stamp>` | true | `develop` | yes |
| `main`, `release/*` | `v…-rc.<stamp>` | true | `release` | yes |
| a `v*` tag | `vX.Y.Z` | false | `release` | no |

A local build stamps neither and has no channel. `--version` names the stamp after the version, as in
`writ version v0.1.0-dev.<stamp> (develop), build <commit>`, `(release)` or `(release, prerelease)`, and `version`'s
result carries `channel` and `prerelease`. Each release is tagged at the commit it was built from.

**What a run upgrades to is decided by one source, first to last**, in §11's order, with the build's stamp beneath
configuration as its compiled-in default:

| Source | Decides | Pre-releases, unless `--prerelease` is given |
| --- | --- | --- |
| `--from <archive>` | that archive, its checksums file beside it; GitHub is not asked | -- |
| `--channel <channel>` | the newest release on `develop` or `release` | no |
| `DEVLORE_VERSION=<tag>` | that release, whatever its channel; `latest`, the installers' default, pins nothing | -- |
| `self.channel` | the newest release on that channel | `self.prerelease`, false if unset |
| the build's stamp | the newest release on the stamped channel | the stamped switch |

The pre-release switch comes with the channel that decides, never assembled from two places, and means something only
on `release`: every `develop` build is a pre-release. A pin beside `--channel` is ignored, because a flag always wins,
and `--prerelease` beside a pin has no effect, because a pin names one release; a note says so in each case. With no
archive, no channel and no pin, the command refuses and names `--channel` and `self.channel`.

**Switching is one command, and it stays switched.** `writ self upgrade --channel release` moves the suite to
`release`, and because the builds it installs are stamped `release`, every later plain `self upgrade` stays there,
unless a `DEVLORE_VERSION` pin or `self.channel` is set, either of which outranks the stamp. `--prerelease` persists
that way only while what it installs is itself a pre-release; the standing choice is `self.prerelease: true` beside
`self.channel: release`. Both settings are shared, read by every program, because the channel belongs to the suite;
the configuration a new install starts from documents them as comments and sets neither, since a value there would
outrank every build's own channel.

**GitHub is asked without a token, and with one when given** (ruled 2026-09-30 for the installers: "we read it and
put it into the request headers, if it's set"). `GH_TOKEN`, when set, goes as the `Authorization` header on requests
to `api.github.com` and nowhere else; the archive and its checksums file download from their public addresses, so the
API is asked only to find the release, within the anonymous limit of 60 requests an hour. Nothing prompts. Nothing is
installed that is not verified: the archive's SHA-256 must match its line in the release's checksums file and, from
GitHub, the asset's own `digest`. It is unpacked into a scratch directory, contained as the
[archive provider](3.5.1-archive-provider.md) contains an archive, and the directory goes when the command ends,
interrupted or not. `--dry-run` finds, downloads and verifies the release, reports what it would upgrade, and changes
nothing.

Upgrading unasked is [#83](https://github.com/NobleFactor/devlore-cli/issues/83)'s (ruled 2026-09-30: "we will not
worry about auto-upgrade at this point. we leave that for #83.").

## 4. Arguments and flags

**Positional arguments** are the objects the verb acts on, and only that. A command takes positionals when the
list is open-ended (`lore deploy <package>...`) and flags otherwise.

**Persistent flags** are declared once on the root command and mean the same thing everywhere:
`--config`, `--silent`, `--verbose` / `-v`.

**The common set is persistent too.** All four in-scope programs register the whole set on their root
command, so every command of every one of them accepts every flag. This is how `aws` and `az` do it —
`--output` is global there, not per-command — and it is what makes the convention learnable: a user who
learns `-o yaml` on `lore` types it on `star` without checking.

**A flag with nothing to act on is inert, not an error.** For renderings this is established practice, and
was verified rather than assumed — both of these exit 0 and print output byte-identical to the same command
without the flag, because each prints a fixed human format that `--output` cannot touch:

```bash
aws configure list --output json
az --version --output json
```

For `--store` the same rule is **reasoned, not precedented**. None of the five surveyed tools has a document
store, so none can supply an example. The argument is internal: a command that writes no document leaves a
valid store untouched, which is a no-op and not a failure — the flag named a real place that this command
had no reason to write to.

Uniform availability is worth more than pruning flags per command, and pruning per command is what produced
twelve hand-rolled variants.

**The reserved set.** These names are owned by the shared convention. A command may not redefine, retype, or
repurpose them:

| Flag | Short | Type | Meaning |
| --- | --- | --- | --- |
| `--filter` | | string, repeatable | `field=value`, AND logic |
| `--jq` | | string | jq expression, applied after `--filter` |
| `--output` | `-o` | string | How the result is rendered; `NAME` or `NAME=ARGUMENT`. §7, §8 |
| `--store` | | string | The execution store's root. §6 |

The convention reserves `--scope` too, for the name of a deployment's scope. That flag isn't in the table, because most commands don't have it. On all four programs, `workflow verify --scope` picks the documents of one scope. The selector that says which scopes an operation runs on is `writ`'s alone, and nobody has built it (§4.1). No command may take the name for anything else.

`--output` / `-o` selects the **rendering**, matching `az` and `kubectl`. It is deliberately not a
destination: a user typing `-o json` must never be silently creating a file named `json`. See Design
decisions.

**A destination is a positional operand, never a flag.** Ruled 2026-09-01. A command that writes a file
or fills a directory names the place as an operand — `lore bundle @<manifest> <output>`,
`lore onboard --from <source> [<dir>]` — the way `cp`, `aws s3 cp`, `gsutil cp`, `kubectl cp`, `tar` and `zip`
do. The surveyed tools reach for a flag only when the output is optional *and* a file, and that flag is
`-o` (`docker save`, `pandoc`), which this convention has already given to the rendering. So there is no
destination flag to name: `--dest`, `--to` and `--target` were each weighed and declined, the last because
`--target` is the name `writ` retires for `--scope`. An optional destination is an optional trailing
positional with a stated default, as `onboard`'s directory defaults to `.`.

**No boolean format flags.** `--json` is not a flag; `--output json` is. A boolean cannot express a third
format, which is why two `writ` commands cannot emit YAML today.

### `--scope`: which execution contexts an operation runs on

**Not built.** [#762](https://github.com/NobleFactor/devlore-cli/issues/762) owns the change, and until it lands `writ` takes `--target`, with one value.

This selector is `writ`'s alone, and a different flag from the filter of the same name on `workflow verify`. `lore` deploys into a package's own execution scope ([2.4](2.4-hermeticity-guarantees.md) §Lore Package Scope). `star` and `devlore-test` have no deployment surface. It's persistent on `writ`'s root, because all four lifecycle verbs take it.

| Flag | Short | Type | Meaning |
| --- | --- | --- | --- |
| `--scope` | | string, **repeatable** | Restrict the operation to these scopes. `[--scope=<name>]...` |

A **scope** is a named execution context: a name, a target root, a confinement boundary, an elevation
posture, and its own graph. The scope names a directory in the root of a layer repository, and the
directories beneath it are projects. `Home/.config/app/x` deploys to `<home>/.config/app/x`; paths are
preserved. A scope *has* a target root, and that root is generally not known until runtime.

**Repeatable because the default is plural.** Absent the flag, every scope the layer defines runs, each as
its own graph, in order. A single-valued flag would make "System and ProgramFiles but not Home"
inexpressible, and on Windows that is the ordinary case.

Five scopes are builtin, reserved on **every** platform and defined on some:

| Scope | Unix | Windows | Elevation |
| --- | --- | --- | --- |
| `Home` | `os.UserHomeDir()` | `os.UserHomeDir()` | no |
| `System` | `/` | `%SystemDrive%\` | required |
| `ProgramData` | undefined | `%ProgramData%` | required |
| `ProgramFiles` | undefined | `%ProgramFiles%` | required |
| `ProgramFilesX86` | undefined | `%ProgramFiles(x86)%` | required |

The capitalization is the platform's own. `LOCALAPPDATA` and `APPDATA` are deliberately absent: Microsoft
documents no supported way to relocate **Local** AppData, so it is pinned beneath `%USERPROFILE%` and reaches
through `Home` as an ordinary relative path, while **Roaming** *is* redirectable under domain policy, so a
builtin would hardcode a location an administrator is entitled to override.

**Data is skipped; instructions are refused.**

| Situation | Behavior |
| --- | --- |
| A layer carries `ProgramFiles/` on a Unix machine | skipped, silently |
| `--scope=ProgramFiles` on a Unix machine | error: not defined on this platform |
| Config introduces a scope named `ProgramFiles`, on **any** platform | error: a builtin name |

The first is data: the repository is shared across machines, and that directory is there for the Windows
ones. The second is an instruction that cannot be carried out. The third is reserved everywhere rather than
only where it resolves — otherwise one repository would mean two things on two machines, which is the failure
the layer model exists to prevent. Segments answer the same shape the same way, and the rule generalizes:
**a directory that does not apply is skipped, a flag that cannot apply is refused.**

**Elevation is per scope**, and automatic: updating `/` or `%SystemDrive%\` runs as a sudo user on Unix and
as an Administrator on Windows, as needed. A scope declares that it requires elevation;
[6.1](6.1-authorization.md)'s `authz.Provider` satisfies it, through the broker and the runner standing for root ([2.7](2.7-control-plane.md), [6.2](6.2-process-pool.md)).

## 5. The output model

**The split.** Everything a command emits is one of four things:

- A **result** — the answer the user asked for. Machine-readable, JSON by default. Always stdout.
- **Narration** — progress, warnings and errors. For a human. Always stderr. A program devlore runs narrates on its own stderr, which reaches devlore's narration stream as it was written; filtering is each program's business, by its own flags.
- **Events** — for observers, through OpenTelemetry, never on stdout or stderr. Diagnostics are events (ruled 2026-10-23; [2.8](2.8-eventing-infrastructure.md) § Ruled 2026-10-23 and 2026-10-24).
- **Documents** — definitions and traces. Never stdout; they go to the execution store (§6).

A result is written to a file by shell redirection, not by a flag: `lore list > packages.json`. The suite
adds no `--output <file>`, because stdout already is one.

The consequence that makes this worth enforcing: `command -o json | jq` works, always, with narration
still visible on the terminal. Nothing a command says about its progress can corrupt what it returns.

**Narration goes through the status narrator,** with `cli.Note`, `cli.Warn`, `cli.Error` and `cli.Success`, and never through `fmt.Print*` or `os.Stdout`. A direct write to `os.Stdout` from a command package is a defect, and §14 tests for it.

**Exit status isn't output.** A command reports failure through its exit code (§9), not by printing to stdout.

## 6. `--store`: the execution store

The third stream is not an output directory. It is a **store**, with a layout, a cardinality rule, and an
index, defined in [`cmd/internal/cli/store.go`](../../cmd/internal/cli/store.go):

- A **workflow definition** (`op.Graph` today, `Definition` after the rename,
  [#451](https://github.com/NobleFactor/devlore-cli/issues/451)) is the immutable plan. It persists **once**,
  under `GraphsDir()`, keyed by its checksum.
- An **execution trace** is one run's serialized executor state. It persists **per run**, under `TracesDir()`,
  in a per-definition subdirectory, tied back through `Trace.GraphChecksum`.
- The cardinality is one definition to many traces, and a per-definition run index records them.

A workflow, then, is what the store holds documents *of*: one definition and the execution traces of its runs.
The two words are the user's vocabulary wherever a document is named -- help, results, this document -- and
"graph" is the code's until #451 retires it there too.

That structure is what makes a trace useful beyond the run that produced it: reconciliation, troubleshooting,
dependency analysis, and — the reason it must be durable rather than incidental — pausing a run and resuming
it later.

`--store <dir>` names the store's **root**. It relocates the whole store: both subdirectories together, with
the checksum-keyed layout and the run index intact. A command that writes loose files into `--store` has not
implemented this flag — it has broken the tie between a trace and the definition it ran.

The store is older than the flag, and users already knew it: the help of `writ secret encrypt` says "graph and trace persist to the execution store with receipts recorded." `--store` added a way to point at a different one.

### `workflow`: the store's documents, by name

**Ruled 2026-09-11.** The only name a document has on disk is its checksum: `graphs/sha256-<hex>.yaml`, and
`traces/sha256-<hex>/<time>.yaml` beneath it. The name a person uses -- writ's Home scope, yesterday's run --
lives in the run index (`index.ndjson`: tool, scope, checksum, time) and in the document's origin. So the store
is addressed through the index, by the shared root's `workflow` group, identical on every program:

```text
<program> workflow list
<program> workflow verify [--tool <name>] [--scope <name>] [--kind definition|trace] [--latest] [<document>...]
```

- **`list`** reads the index and returns one record per workflow: `tool`, `scope`, the definition's checksum, the
  run count and the latest run's time. A result like any other: `-o table` for a person, `--jq` to select.
- **`verify`** selects documents from the index and verifies each: the definition and every execution trace of
  the selected workflows, one [VerifyReport] per document. `--kind` narrows to one kind; `--latest` keeps only the
  newest trace per definition. The signing-policy ladder and `--allowed-signers` are the verifier's and are
  unchanged.
- **Selectors default to the invoking program.** `writ workflow list` lists writ's workflows; `--tool lore` asks
  for another program's. `--scope` and `--kind` default to all.
- **A path operand names a document from outside the store**, and is the form for one that arrived by other
  means: `workflow verify --signing-policy=reject_external ~/Downloads/shared-plan.yaml`. Operands and selectors
  do not mix in one invocation; the refusal names both.

`writ verify` retires into `writ workflow verify` by deletion (§13). The old spelling was a verb at the root
beside the lifecycle verbs, which all act on the deployment; a reader reaching for "check my environment" chose
it and was wrong ([#782](https://github.com/NobleFactor/devlore-cli/issues/782)). The noun says what it acts on.

**Why not `--output`.** `az` and `kubectl` both use `--output` / `-o` for the *format*; `docker build` uses it
for a destination. The name is ambiguous across the very tools this suite borrowed from, and the meaning most
users carry — format — is the one we adopt for `--output` itself. A flag that means the opposite of what a user
expects is worse than a flag they have never seen. "Store" collides with nothing and names a thing rather
than a direction.

## 7. `--output`: how the result is rendered

`--output` / `-o` selects the rendering. Its value is a format name, or `NAME=ARGUMENT` for a format that
needs one (§8). The set, alphabetically: `csv`, `json`, `list`, `markdown`, `none`, `table`,
`template=<body>`, `terminal`, `value`, `yaml`.

**Ten names in one list answer "what exists" and never "which one do I want", so each rendering declares the
reader it serves.** The group is a property of the formatter -- `result.Formatter` answers `Group()` -- rather
than a table kept beside the set, because a table is a second place that knows the renderings and drifts the
first time one is added.

| Group | Renderings | What it is |
| --- | --- | --- |
| Composed | `template=<body>`, `value` | you chose the shape, in the filter stage |
| Document | `markdown`, `terminal` | a document; its source, or that document rendered |
| Nothing | `none` | the exit code and the side effects are the result |
| Records | `list`, `table` | records laid out for a person |
| Serialized | `csv`, `json`, `yaml` | lossless; a library reads it back |

The groups are how §10 decides what goes to a pager, and they are the headings under which `--output`'s own
help and the generated man pages list the renderings. **`yaml` is serialization, not a human rendering**: all
three serialized renderings round-trip, and that yaml is pleasanter to read than json is a property of yaml,
not a different job.

**The two Document renderings are a chain.** `markdown` derives a document from the normalized JSON; `terminal`
renders that document for a screen, consuming the markup and re-emitting it as bold, italic, color, indented
blocks and box-drawn tables. It is the one formatter that presents another formatter's output rather than the
JSON, and the only one that emits escape codes -- always, piped or not, so §10's rule holds. A caller who wants
no escape codes asks for `markdown`.

Reshaping is not a rendering. Selecting fields, mapping, and interpolating happen in the filter stage
(`--filter`, `--jq`), which composes with every format. `aws`, `az`, and `gcloud` all take this shape: a
query language reshapes, a format renders, and neither borrows the other's job.

**JSON is the default**, following `az`. A command's result is data first, and the common case — a script or a
pipe — should need no flag at all.

**A command does not switch format based on whether stdout is a TTY.** A pipeline that behaves differently
when observed is unreproducible. A human wanting a table asks for one: `-o table`.

**Adding a formatter** is a change to `pkg/result`, never to a command. A command needing a shape the set
does not have reshapes with `--jq` and renders with `value`.

**`value` expects a projection.** It renders whatever it is handed, so a whole nested structure comes out as
one line with its nested members as compact JSON. That is readable, and it is not what a pipe wants. It is
the same expectation `gcloud` states by requiring a projection for its `csv` and `value` formats. The
intended use is `--jq` first:

```bash
writ reconcile --jq '.entries[] | "\(.target) is \(.state)"' -o value
```

**One table formatter, no exceptions.** `table` is a general rendering and belongs in `pkg/result` like the others. No command owns its own. The table that `lore search` laid out by hand until [#775](https://github.com/NobleFactor/devlore-cli/issues/775) shows why: it wrote through `fmt.Printf` rather than the sink, hard-coded its column widths, measured truncation in bytes, and folded a boolean into a name column as a `*` suffix. The shared formatter fixed all four, and `installed` is a field that `--output json` emits.

A **domain** rendering is a different question. `lore list` once registered `--format manifest`, which meant
something only to lore; [#779](https://github.com/NobleFactor/devlore-cli/pull/779) removed it with the stub
it decorated. The rule stands for the next one: a domain rendering is an app-specific flag outside the common
set -- never a value added to the shared formatter list.

## 8. The pipeline: two stages, one flag each

Everything a command emits as a result passes through two stages, and each stage is owned by exactly one
flag:

```text
                   FILTER STAGE                    FORMAT STAGE
                (value ──► value)               (value ──► bytes)

              ┌──────────┐  ┌────────┐        ┌──────────────────────┐
 result ─────►│ --filter │─►│  --jq  │───────►│      --output        │──► sink ──► stdout
  value       │ field=v  │  │  gojq  │        │                      │
              └──────────┘  └────────┘        │ Serialized           │
                                              │   csv json yaml      │
               reshape: select, map,          │ Records              │
               project, interpolate           │   list table         │
               composable, any order          │ Document             │
                                              │   markdown ──┐       │
                                              │   terminal ◄─┘       │
                                              │ Composed             │
                                              │   template=<body>    │
                                              │   value              │
                                              │ Nothing              │
                                              │   none               │
                                              └──────────────────────┘
                                                 pick exactly one
```

`terminal` is the arrow inside the box: it renders what `markdown` produced, rather than the JSON. Every other
rendering presents the JSON directly.

**Reshaping is not rendering.** Choosing which fields appear, mapping over a list, and building a string are
the filter stage's work, and they compose with every format. `aws`, `az`, and `gcloud` all take this shape --
a query language reshapes, a format renders, and neither borrows the other's job.

**`--filter` selects from a list.** A null result stays null. Any other result that isn't a list refuses the filter, and the command exits `1`. `--jq` takes any result.

### From a Go value to a presentation

The pipeline has two stages, and the first is total: **every result becomes JSON before anything renders
it.** JSON is the native format, and `table`, `csv`, `list`, and `value` are presentations of that JSON --
not of the Go value behind it.

```text
  Go value            JSON                    presentation
     |                  |                          |
     v                  v                          v
  +--------+       +---------+   filter      +-----------+
  | struct |------>| object  |-->--filter--->|  --output |--> stdout
  | slice  | stage | array   |   --jq        |           |
  | map    |   1   | scalar  |               |  json     |  serialize
  | scalar |       | null    |               |  yaml     |  serialize
  +--------+       +---------+               |  table    |  }
                                             |  csv      |  } one key derivation,
                        stage 2 ------------>|  list     |  } four presentations
                                             |  value    |  }
                                             |  template |  applied to the value
                                             |  none     |  discards
                                             +-----------+
```

Stage 1 runs once, at the head of [Pipeline.Emit], so the filter and the formatter see the same data. A
formatter called directly renders what it is handed; a *command* never does that, which is what makes the
rule below true of everything a user sees.

Normalizing first is what keeps the presenters honest, and the cost of skipping it is measurable -- see
"What PowerShell gets wrong, and why" below. It also decides field NAMES: a struct field carries its
`json:` tag through every rendering, and those are the names the Starlark surface shows a customer. Before
stage 1 ran here only the jq filter normalized, so `-o list` named a field `UnitCount` while
`--jq . -o list` named the same field `unit_count`.

**Numbers stay `json.Number`.** Decoding to `float64` rounds any integer past 2^53 -- the defect
[#712](https://github.com/NobleFactor/devlore-cli/issues/712) records against the document codec -- so a
presenter renders the literal digits it was given. `gojq` needs int64 and float64 and gets them inside the
jq filter, where the conversion is gojq's requirement rather than this pipeline's.

#### The shapes a presenter must answer for

| | Shape | Example |
| --- | --- | --- |
| S1 | scalar | `"active"`, `3`, `true`, `null` |
| S2 | array of scalars | `["a","b"]` |
| S3 | flat object | `{"name":"x","state":"active"}` |
| S4 | nested object | `{"name":"x","health":{"runs":3}}` |
| S5 | array of flat objects | `[{...},{...}]` -- **the table** |
| S6 | array of objects, differing keys | union, with holes |
| S7 | array of arrays | positional rows |
| S8 | empty array, or null | |

`json`, `yaml`, and `none` are shape-independent: the first two serialize anything, the third discards.
`template=BODY` hands the value to a template. The rules below govern the four that lay data out.

#### Keys are derived once; presentations differ

One derivation serves all four. A command's result is JSON before a presenter gets it, so its columns are that JSON's keys, sorted alphabetically. Only a caller that hands `pkg/result` a Go value directly, which no command does, gets what the Go type says: a `csv:"name"` tag renames a field, `-` omits it, a [HasHeaders] implementation overrides inference entirely, and a struct otherwise contributes its exported fields in declaration order.

What differs is whether records share a schema.

- `table`, `csv`, and `value` derive **one** column set -- the union of keys across every record -- and
  every record fills it, leaving holes where a key is absent.
- `list` gives each record **its own** keys. That is what makes it right for S6.

| Shape | `table` / `csv` / `value` | `list` | `markdown` |
| --- | --- | --- | --- |
| S1 | one row, one column, no header | the value alone, no key | a string is the document, verbatim; any other scalar alone |
| S2 | one column, one row per element | one value per line | a bullet list |
| S3 | one row | `key : value` per field | a GFM table: header row, one row |
| S4 | one row; nested values as compact JSON | as S3, nested values as compact JSON | as S3; nested values as compact JSON |
| S5 | one row per element; columns = union | one block per element, blank line between | a GFM table, columns = union |
| S6 | as S5; absent keys render empty | as S5 -- each block shows only its own keys | as S5; absent keys render empty |
| S7 | one row per inner array, positional, no header | one block per inner array, values unkeyed | a bullet list, each inner array compact JSON |
| S8 | nothing, exit 0 | nothing, exit 0 | nothing, exit 0 |

**`markdown` gives a GFM table where the key derivation yields headers and a bullet list where it does not.**
GitHub-flavored markdown has no headerless table -- the delimiter row is required -- and synthesizing column
names would name fields the data does not have. A scalar string passes through untouched, because a command
whose result is prose is returning the document itself; `terminal` then renders whichever of those `markdown`
produced.

**A non-scalar cell renders as compact JSON.** `{"runs":3}`, `["a","b","c"]`, at any depth, never
truncated. Three reasons over the alternatives:

1. Columns stay shallow and predictable, which is the property that makes `table` and `csv` usable at all.
   Flattening to `health.runs` makes column count a function of data depth.
2. The cell holds the native format, so it pipes back into `jq`.
3. It loses nothing. Refusing a nested value would be defensible, but it makes a command author's shaping
   mistake into a user's error.

Flattening remains available where it belongs -- in the filter stage, chosen explicitly:
`--jq '{name, runs: .health.runs}'`.

#### What PowerShell gets wrong, and why

PowerShell has the richest formatter set in this survey, and its inline rendering of a nested value is the
choice adopted above. Three of its behaviors are rejected, and all three have one cause: **it formats .NET
objects by their properties, without normalizing first.** Measured against pwsh 7.5.4.

| Behavior | Output | Cause |
| --- | --- | --- |
| Depth truncates at the third level | `@{c=}` -- the value of `d` silently gone | the property walk stops |
| Type names leak | `System.Collections.Hashtable`, where an object gives `@{k=v}` | different .NET types |
| Arrays are reflected over | `Length LongLength Rank SyncRoot IsReadOnly ...` | an array is an object with properties |

Stage 1 makes all three impossible here. By the time a presenter sees the value it is JSON: no
Hashtable-versus-object distinction exists, an array is an array, and nothing has properties to reflect
over. That is the argument for normalizing before presenting, stated as a consequence rather than a taste.

**Rejected: automatic table/list switching.** PowerShell renders four properties or fewer as a table and
five or more as a list. The same command changes shape because someone added a field. §10 rejects TTY
adaptation because a pipeline that behaves differently when observed is unreproducible; switching on
property count is that defect with a different trigger. Neither `aws`, `gcloud`, nor `kubectl` does it.

**Divergence: S6 unions keys rather than sampling the first record.** `Format-Table` takes its columns from
the first object and blanks every key the later ones introduce:

```powershell
$het = @(
  [pscustomobject]@{ name="x"; state="active" }
  [pscustomobject]@{ name="y"; runs=3; findings=@("a","b") }
  [pscustomobject]@{ kind="package"; action="install" }
)
$het | Format-Table

name state
---- -----
x    active
y

        <- runs, findings, kind, and action are gone, and nothing says so
```

A sparse table is a worse presentation than a dense one. Silently dropping columns is a worse *answer*. We
take the sparse table, and `list` exists so heterogeneity has a rendering that is not sparse.

#### `list`: one field per line

`list` is the rendering for a result that is wide, heterogeneous, or both -- where `table` is unreadable and
`json` is punctuation a reader has to see past.

```text
name  : x
state : active

name     : y
runs     : 3
findings : ["a","b"]
```

Keys are padded within a record, not across the stream, so a heterogeneous stream does not pay for its
widest key everywhere. Records are separated by a blank line. The separator is `` : `` with the colon
aligned, deliberately not `key: value`, which would read as YAML and invite the belief that it is -- `-o
yaml` is one flag away and means something different.

`aws` has no equivalent; `gcloud` ships `list` and `flattened` as separate formats. One suffices here
because the compact-JSON cell rule already handles the nesting that `flattened` exists to spread out.

### A format that needs an argument carries it

`--output template=<body>` is one flag with one value. The alternative -- a sidecar `--template` flag -- gives
the format stage two inputs and needs a rule about how they interact:

```text
                                              ┌──────────────────────┐
                                     ────────►│      --output        │
                                              │                      │──► sink
                                     ────────►│      --template      │
                                              └──────────────────────┘
                                                mutually exclusive --
                                                a rule to document,
                                                enforce, and get wrong
```

The `NAME=ARGUMENT` form deletes that rule rather than stating it: conflict is impossible by construction, not
prevented by validation. `kubectl` ships exactly this -- `-o go-template=...`, `-o jsonpath=...`,
`-o custom-columns=...` -- and gcloud's `NAME[ATTRIBUTES](PROJECTION)` is the same idea with richer syntax.
A sidecar flag is docker's shape, and docker has it only because `--format` *is* the template.

Parsing splits on the **first** `=`, so an argument containing `=` is unaffected.

**Presets stay named.** `csv` and `value` are two names, not one name plus an argument, because two values a
user can guess beat one value with an argument they must look up. gcloud ships the same two names for the
same reason.

**The delimited pair splits by consumer, not by separator.** `csv` quotes, so a parser round-trips it;
`value` does not, so a shell reads exactly what was composed. A quoted tab format -- `tsv` -- sat between
them until 2026-08-30 and served neither. `cut` and `awk -F'\t'` have no quote awareness, so quoting a field
that contains a tab does not rescue them: the row still splits and they get `"a` and `b"` rather than `a` and
`b`. Quoting helps only a caller running a real parser, and that caller is better served by `csv`, which
every standard library reads. gcloud and aws each ship a raw delimited format (`value`, `text`) and no
`tsv`, and the naming is the reason: `tsv` promises round-tripping, and a format that does not quote cannot
keep that promise.

## 9. Errors and exit codes

**The suite reports the BSD sysexits set** — the same thirteen `Declare-BashScript` defines for the shell
scripts beside these programs, so a status means one thing across the whole toolchain (ruled 2026-09-12).
`install.sh` stops with the same set, one status for each cause: 64 for usage, 65 for an archive it cannot verify, 69
for a missing tool or a refusal from GitHub, 70 for a failed `self install`, 75 for GitHub's spent rate limit, and 78
for an unsupported platform (ruled 2026-10-09, [#1037](https://github.com/NobleFactor/devlore-cli/issues/1037)).

Two codes sit outside that set and carry the most traffic:

| Code | Meaning |
| --- | --- |
| `0` | success |
| `1` | the command ran and the answer is failure: a verification failed, drift was found, a package is missing |

The rest say the command could not run as asked, and which way:

| Code | Name | Meaning |
| --- | --- | --- |
| `64` | `EX_USAGE` | command line usage error |
| `65` | `EX_DATAERR` | data format error |
| `66` | `EX_NOINPUT` | cannot open input |
| `69` | `EX_UNAVAILABLE` | service unavailable, or a missing dependency |
| `70` | `EX_SOFTWARE` | internal software error |
| `71` | `EX_OSERR` | system error, such as a failure to fork |
| `72` | `EX_OSFILE` | a critical operating-system file is missing |
| `73` | `EX_CANTCREAT` | cannot create an output file |
| `74` | `EX_IOERR` | input or output error |
| `75` | `EX_TEMPFAIL` | temporary failure; the user is invited to retry |
| `76` | `EX_PROTOCOL` | remote error in protocol |
| `77` | `EX_NOPERM` | permission denied |
| `78` | `EX_CONFIG` | configuration error, such as an unsupported platform |

**The mapping rule.** A command returns an error; [ExitCode] turns it into a status. An error carrying its own code, from [ExitWith], keeps it. Cobra's own refusals of the command line (an unknown flag, an unknown command, a wrong argument count, a flag value that the command doesn't accept) are usage errors and exit `64`, because the command couldn't run as asked. **A value that `--output` doesn't accept is one of them** (ruled 2026-09-13: the value arrives on the command line and never from a file, and the flag layer rejects it before any command runs). `help`, a command's `--help`, a group by itself and `--version` render no result, so they ignore that value. A missing input is `66`, an internal error `70`. Everything else is `1`.

An error message names what failed, what was expected, and what the user can do. It goes to stderr. Technical
errors are rewritten at the boundary rather than surfaced raw; a Go error string is a diagnostic, not a
message.

**No usage text on an error (ruled 2026-09-02).** Not after a command that ran and failed, and not for a bad flag, a wrong argument count or an unknown subcommand either. Cobra funnels every error through one exit and, by default, follows each with the full usage block; that block knows nothing of the context and gives no specific guidance, so it's noise in every case. [NewRootCmd] sets `SilenceUsage: true`, which cobra honors for every command beneath it, and no program sets it on its own. The guidance a user needs is in the message. A usage error, `64`, names the flag or the command. For a command that doesn't exist, the message also suggests the names that are close to it, if there are any, and the line after it says which help to read: ``Run 'writ repo --help' for usage.``

## 10. Interactivity and TTY

- Prompt only when stdin is a TTY. A non-interactive invocation that would prompt fails instead, naming the
  flag that would have supplied the answer.
- **A confirmation is the exception** (ruled 2026-10-19, #1005: "Follow Docker's behavior."). A yes-or-no question
  before a destructive step reads its answer from stdin whether or not stdin is a terminal, so `echo y | ...`
  answers it; only `y` or `yes` confirms, and no answer, an empty line or end of input, is No. `--force` answers
  yes without asking. `--unattended` asks nothing and takes the default, No. Declining, by answer or by
  `--unattended`, changes nothing and exits 0, as docker's declined prompts do. `self uninstall` is the first.
- Color and progress indicators only when stderr is a TTY. The result stream gets color from one rendering, `--output terminal`, and only because the caller asked for it (§7).
- `--silent` suppresses narration. It never suppresses the result, and never changes the exit code.

**The interaction model (ruled 2026-09-03).** Two kinds of child process, two rules. A child run for its
output -- `git`, `shellcheck`, anything a provider executes -- is captured, always, and never sees the
terminal; executing a graph never needs a TTY, and the only thing a graph may do with the terminal is a
prompt under the rule above. A child launched for the user to drive -- `$EDITOR` under `config edit`,
`man` under `man` and `help`, and no other -- receives the three standard streams through one seam,
[RunInteractive], which refuses when stdin or stdout is not a terminal and names what to do instead. The
first rule of §14 covers every other use of `os.Stdout`.

Two children fall between those rules. The pager of a long result reads the result from a pipe, and gets stdout and stderr ([Paging](#paging)). The `git clone` of `writ repo set` writes its progress to stderr, so a question about a password reaches the user.

An interactive command -- onboarding and migration first -- works the way an agent's terminal does. `writ migrate` doesn't yet: it takes `--non-interactive`, and [#762](https://github.com/NobleFactor/devlore-cli/issues/762) brings it here.

1. It is interactive only when a TTY is present, through `cmd/internal/console`; without one, `--unattended`
   runs on defaults, `--from <answers>` replays a recorded set, and anything still undecided fails naming
   the flag.
2. Each decision is one question with a short menu and a default, asked once, and never about something a
   flag already settled.
3. Every answer is recorded into the artifact the command produces -- the manifest, the migration plan --
   so the interactive run and the unattended run produce the same artifact, and the artifact is the record.
4. Progress narrates on stderr; the artifact is the result on stdout, so `-o` and `--store` behave the same
   in both modes.
5. Stop anywhere and resume: the recorded answers so far are the checkpoint.
6. The flow never opens an editor or a pager; it shows the diff or the draft and asks.

A `!` prefix, so the user can run a shell command mid-flow and have its output land in the flow, is an
open question, raised 2026-09-03 and not yet designed.

### Paging and color answer to the environment

Researched and ruled 2026-09-14. Both are settings a user makes once for every program on the machine, so a
program that ignores them is the odd one out. Both are inputs rather than probes, so honoring them keeps §7's
rule that a rendering does not change when it is observed.

#### Paging

A long rendering a person reads goes to a pager, as `git` does it. All four conditions, or none:

1. **stdout is a TTY.** Piped or redirected output never pages, so `--output json > file` is the same bytes with
   or without a terminal.
2. **The rendering is in the Records or Document group**: `list`, `table`, `markdown`, `terminal`. Serialized,
   Composed and Nothing never page on their own.
3. **The output does not fit on one screen.** `less -FRX` semantics: quit if it fits, keep color, do not clear
   on exit.
4. **Nothing refused it.**

Two flags on the shared root, both git's:

| Flag | Effect |
| --- | --- |
| `--no-pager` | never page |
| `--paginate` | page whenever stdout is a TTY, including a short result and a Serialized or Composed rendering |

**Given both, `--no-pager` wins.** They are not mutually exclusive, because git's are not: `git -p -P log` and
`git -P -p log` both exit 0, git taking the last one given. Refusing the pair would mean a usage error, and
cobra words that refusal in a way §9's mapping does not recognize, so it would exit 1 where a usage error is
64 -- a defect manufactured by the refusal itself.

**Neither joins the common set.** §4's set is the four flags of the result pipeline, and §14's invariants hold
every program to binding all four with the shared root's own usage text. These two take no value and change no
rendering -- they are behavioral switches, as `--dry-run` is -- so the set stays at four. A subcommand that
binds `-p` for itself is still reported, because the no-own-output-flag walk catches a shorthand an ancestor
already carries.

**Which pager runs and whether to page are two questions**, as they are in git, and nothing answers both.

*Which*: `$DEVLORE_PAGER`, then the `pager` configuration key, then `$PAGER`, then `less -FRX` -- git's order
with `core.pager` in the middle. `$DEVLORE_PAGER` is to this suite what `$GIT_PAGER` is to git: a pager for
these programs that differs from the one everything else uses. An empty value anywhere in the chain disables
paging outright, as `GIT_PAGER=` and `core.pager=` do. No flag names a pager; git has none either.

*Whether*: the two flags above and the group rule. `--no-pager` refuses this invocation and leaves the
configured pager alone for the next one; `--paginate` insists, whatever the group; neither changes `pager`.

A boolean that disables paging in configuration is deliberately absent, as it is in git: empty the command, or
refuse per invocation.

| Source | What it says |
| --- | --- |
| POSIX, `man` | `PAGER`: "Determine an output filtering command for writing the output to a terminal. … If the *PAGER* variable is null or not set, the command shall be either *more* or another paginator utility documented in the system documentation." |
| git, `git-var` | `GIT_PAGER`: "The order of preference is `$GIT_PAGER`, then the value of `core.pager` configuration, then `$PAGER`, and then the default chosen at compile time (usually `less`)." |
| git, `git` | `--paginate`: "Pipe all output into less (or if set, $PAGER) if standard output is a terminal." `--no-pager`: "Do not pipe Git output into a pager." No option takes a pager command. `GIT_PAGER` set empty or to `cat` launches no pager. |

`less` itself is not POSIX; it is Mark Nudelman's, copyright 1984. POSIX's own fallback is `more`.

#### Color

**`NO_COLOR` is honored everywhere the suite adds color.** The rule, from no-color.org:

> Command-line software which adds ANSI color to its output by default should check for a `NO_COLOR` environment
> variable that, when present and not an empty string (regardless of its value), prevents the addition of ANSI
> color.

It is a convention, not a standard, and no standards body stands behind it. The site credits no author; its
repository, `github.com/jcs/no_color`, was created by joshua stein on 2017-08-25. POSIX says nothing about color,
and git does not document the variable.

The case for honoring it is adoption and consistency, not authority. Measured 2026-09-14:

| Adopter | Evidence |
| --- | --- |
| `gh` | `gh help environment` documents `NO_COLOR` |
| Homebrew | `man brew` documents it |
| termenv, Charm's terminal library | `termenv.go:100`: `EnvColorProfile` returns no color when the variable is set |
| lipgloss, and so `cmd/internal/console` | `renderer.go:74` takes its color profile from termenv's `EnvColorProfile` |

no-color.org lists hundreds more, among them npm, Deno, PowerShell, .NET's `System.Console`, pytest, ripgrep,
bat and fd. Those were not verified here.

What decided it is that the suite already disagreed with itself:

| Path | Under `NO_COLOR=1` |
| --- | --- |
| `cmd/internal/console` | color off, through lipgloss and termenv, without the suite asking |
| `pkg/status` narrator | color on: hardcoded escape codes, keyed only off `IsTTY` |
| `--output terminal` | color on: glamour's color profile is fixed to TrueColor |

A convention honored by accident in one place and ignored in two is worse than either consistent answer, and
honoring it costs one environment check per path.

**Since the Charm stack moved to v2 (2026-10-20, #1101),** both tables above are history: termenv and Lip Gloss v1
are gone. Each path now makes its own check, `NO_COLOR` set and not empty:

| Path | Under `NO_COLOR` |
| --- | --- |
| `pkg/status` narrator | color off: `NewNarrator` gives color only to a terminal, and only without `NO_COLOR` (since 2026-12-24) |
| `cmd/internal/console` | color off: its writes go through colorprofile v0.4.3's writer, and its Bubble Tea program takes `tea.WithColorProfile`, both set to Ascii (`noColor`, `console.go`) |
| `--output terminal` | color off: glamour v2 renders full color, and the rendering goes through a colorprofile writer set to Ascii (`TerminalFormatter.Format`) |

The console decides rather than leaving it to colorprofile's detection, because colorprofile honors only a value
`strconv.ParseBool` reads as true (`env.go:116` at v0.4.3): `NO_COLOR=yes` would keep color, where termenv honored
any value (`termenv.go:69` at v0.16.0).

**It suppresses color, not styling.** no-color.org's FAQ: the variable "only signals the user's intention
regarding adding ANSI color to text output." Under `NO_COLOR`, `--output terminal` keeps bold, italic and
underline. A caller who wants no escape codes at all asks for `markdown`.

## 11. Configuration precedence

Highest to lowest: **flags**, then environment variables, then project configuration, then user, then system.
This document owns only the first rung; [`configuration.md`](configuration.md) owns the rest and is
authoritative where the two meet.

A flag always wins. A command must not read configuration in a way that overrides an explicitly passed flag,
including when the flag's value equals its default.

`self upgrade` follows the ladder rung for rung -- `--channel`, then `DEVLORE_VERSION`, then `self.channel` -- with the
channel stamped into the build beneath them all (§3).

### Introducing a name and setting its value

Segments and scopes are extensible sets, and each takes **one key, holding both the names and their values.**
Scopes are a map: a key introduces the name; its value sets it. Segments are an ordered list, because a directory
name carries the extra segments in the order they are declared: each entry introduces a `name`, declares the
`values` it may take, and may set this machine's `value`. The grammar a declaration feeds is
[Selectors](../guides/selectors.md#extra-segments).

```yaml
writ:
  segments:
    - name: ROLE             # introduced and set
      values: [desktop, server]
      value: desktop
    - name: SITE             # introduced; set by WRIT_SEGMENT_SITE or --segment
      values: [aws, home]
  scopes:
    Staging: ~/staging/root  # a custom scope
    Home: ~/staging/home     # a BUILTIN's root, overridden
  vars:
    USER_NAME: "Your Name"   # what templates interpolate, and nothing else
```

**A segment with no value introduces without setting.** The value then comes from the environment or a flag, and
until it has one the segment matches no directory name.

**A segment declares every value it may take,** so a misspelling is refused rather than silently matching nothing.
`--segment NAME=value` and `WRIT_SEGMENT_<NAME>` refuse a name the list doesn't declare and a value its segment
doesn't declare. A declaration is refused when it breaks a rule that
[Selectors](../guides/selectors.md#extra-segments) lists.

**A builtin scope's key overrides its default.** There is no separate override mechanism, so a staging deployment
is aimed by naming the builtin. For `Home` this is the only way: the home directory is resolved from the
account database, and `HOME` cannot move a deployment.

**`vars` holds template variables alone.** It carried segment values as well, which meant a reader had to
know a key's concept from its name; each concept now states its own.

Their builtins differ as well. The segment builtins (`OS`, `DISTRO`, `ARCH`) are detected, never declared: no
entry in `writ.segments` may take their names, and `--segment` and `WRIT_SEGMENT_<NAME>` set them without a
declaration. `OS` and `ARCH` resolve on every platform; `DISTRO` resolves only on a Linux host whose os-release
names a distribution. Scope builtins resolve per platform, and their keys override their roots, so scopes carry a
rule segments do not -- override the root of a builtin that resolves here, never introduce one that does not.

## 12. Help and generated documentation

Help text is the specification a user reads. It states what the command does, what its flags mean, and what
its output is — including, for a multi-artifact command, the names of the artifacts it writes.

**Help wraps to the terminal, and an indent keeps its line.** Flag usage and a list of commands wrap to the width the program reports, with continuations hanging under the text they continue ([#755](https://github.com/NobleFactor/devlore-cli/issues/755)). That width is `COLUMNS`, else the terminal capped at 120, else 100. It counts the columns of a terminal: `é` takes one, `東` takes two, and a tab takes those up to its next stop. A description needs 24 columns beside its name, or as many as its widest word takes. Otherwise it goes on the line below, except beside a flag whose whole line fits. There it stands four columns further in than the name, or less where it needs the room.

A command's `Long` wraps under one convention ([#759](https://github.com/NobleFactor/devlore-cli/issues/759)):

- A line without an indent is prose. It joins its neighbors into a paragraph, so an author's breaks there carry no meaning.
- An indented line is structure, such as a policy ladder, a table or a list. It keeps its break, and wraps only when it's too long itself. It keeps its indent too, except that a line that wraps moves left where it needs the room. In a row of a table, the text after the first column wraps under its own start. A first column wraps too, if it's a phrase wider than the terminal.
- What a reader copies goes below a line that says `Examples:` or `Example:`. Every indented line there keeps each of its characters, the spaces at its end among them, up to the next line of text without an indent. So does a line that starts with a tab, wherever it stands, which is how Cobra writes the help of its own `completion`. A command that stands elsewhere wraps like the words around it, and no test looks for one.

A reader copies a usage line, an alias, an example, a line that starts with a tab, and the name of a flag in the first column of a list, with the word for its value, so none of these ever breaks. Neither does a heading that Cobra writes, such as `Available Commands:`. These lines, and only these, can be wider than the terminal, and so can one word that's wider by itself. Man pages and the generated reference read `Long` as its author wrote it.

**`man` is the one route to man pages (ruled 2026-09-02).** The shared `man [<command>...]` from [NewRootCmd] generates a page and displays it: the program's own, or that of the command it names, such as `man config get`. `man --install [<directory>]` writes the page of every command but `help` and `completion`, to `$XDG_DATA_HOME/man/man1` unless it gets another directory. Both are the same on all four programs. The help of each program lists it. `self install` writes the pages under the prefix. `help [<command>...]` displays what `man` displays, where the page of the command stands in `$XDG_DATA_HOME/man/man1` and there's a terminal for the pager. Otherwise it prints what `--help` prints. Like `--help`, it reads no configuration, so it works with a broken configuration file; `man` reads it only after it has found the command. `star docs man` duplicated the route and `star docs markdown` duplicated `make docs`; [#743](https://github.com/NobleFactor/devlore-cli/issues/743) removed both. `star docs starlark`, the authoring guide, is star's own and stays.

`devlore-docs` generates `docs/cli/**` from the command trees of all four programs. It builds each tree in-process from the program's `NewRootCmd`, star's with its extensions, since [#787](https://github.com/NobleFactor/devlore-cli/issues/787) made star's root an importable package like the other three. `make build` runs it on every build, so a checkout that has built has a current reference. **Git ignores the folder, and CI publishes from it**: `.github/workflows/docs-publish.yaml` runs `make docs` on every push to `develop`, `main`, or `release/*`, copies `docs/guides/` and the reference of `writ`, `lore` and `star` into `NobleFactor/devlore.noblefactor.com`, and **opens and merges** the site PR unattended. Those three are the programs that ship. The pages of `devlore-test` stay in the checkout that generated them ([#956](https://github.com/NobleFactor/devlore-cli/issues/956)).

Two consequences follow, and the second is the one that bites.

A wrong word in the reference is a wrong word in a command's help string, and it is fixed at the source. The
generated files are never hand-edited -- there is nowhere to hand-edit them, since this repository does not
keep them.

**A help string reaches the public site on the next merge to `develop`, with no human in the path.** That is
how "Promise bundle path" was published
([#739](https://github.com/NobleFactor/devlore-cli/issues/739)). Being gitignored makes it *less* visible in
review, not less published: a flag description gets no diff here and no approval there.

## 13. Stability

Greenfield, per the repository's governing principle. There are no released CLI contracts to preserve.

**A flag retires by deletion.** It is not aliased, not hidden, not accepted-with-a-warning. An alias is the
backward-compatibility shim the governing principle forbids, and it doubles the surface every future change
must consider.

### Two version numbers, coupled by policy

**Ruled 2026-08-31.** An application and the documents it writes carry separate version numbers.

| | Scheme | Today | Where |
| --- | --- | --- | --- |
| Application | semver, **computed** by `git describe` | `v0.1.0` | `pkg/application`, `-X` stamp |
| Document format | semver, **declared** as a literal | `schema_version: 1` | `GraphSchemaVersion`, `graph.go:41` |

**Computed against declared is the distinction that matters.** The application version is derived from the
build: `git describe` appends the commit distance and a hash, so it differs between two builds of identical
source. A document format version is written down by hand and changes only when someone changes it. Stamping
a computed version into a document would claim a new format on every build, between formats that are the
same.

**Ruled 2026-08-31: the document version is a semver string whose value tracks the application's, for now.**
That is the hedge. A reader seeing `schema_version: "1.0.0"` can attribute a document to a release without a
lookup table, which is the benefit of one number; and because the value is a declared literal rather than a
computed one, the two can diverge the day a format changes and the application does not -- or the reverse --
without changing anything but the constant. Nothing needs deciding in advance.

The field is a `uint32` today (`GraphSchemaVersion = 1`), which forecloses that: an integer cannot express
`1.2.0`, so a format change would have to become a major bump or go unrecorded. Widening it to a string is
tracked with the rest of [#758](https://github.com/NobleFactor/devlore-cli/issues/758)'s work.

**On the release of a major application version, the store version is bumped with it.** A major release
versions the apps *and* the file formats they write, so a document can be attributed to a release without
consulting a table. This is policy rather than an invariant: the two remain independently versionable, and a
format bumps on its own whenever the format actually changes, major release or not. The policy is revisited
on a regular basis, and the possibility of the two diverging permanently is left open.

What this buys is the distinction [#758](https://github.com/NobleFactor/devlore-cli/issues/758) asks for.
A document whose `schema_version` is absent or below the supported floor was **written by a retired format**;
a document at the current version that fails to decode is **damaged**. Today a trace carries no version at
all, so the two are indistinguishable and both surface as corruption.

## 14. Conformance and enforcement

A test or the linter checks each rule below, except the sixth, which takes a reader. These are the reason the document is worth writing.

| # | Invariant | Enforced by |
| --- | --- | --- |
| 1 | No code writes to stdout directly: neither to `os.Stdout`, nor through `cmd.OutOrStdout()`, which is the same stream under another name ([#794](https://github.com/NobleFactor/devlore-cli/issues/794)). A result goes through [Emit], and a child that needs the terminal through [RunInteractive]. Any other line that has to name stdout, such as one that asks for its width, says why in a `//nolint:forbidigo` comment | golangci-lint's `forbidigo`, on Linux, macOS and Windows (`make lint-all`); `TestOutOrStdout_HasOneUser` and `TestOutputRules_HaveTheseExceptions` in `cmd/internal/cli`. The list below this table says what they see and what they miss |
| 2 | No command registers `--output`, `--store`, or `--json` itself, and no command shadows any flag it inherits, by name or shorthand | [CheckNoOwnOutputFlag], called from every program's root test |
| 3 | All four in-scope roots are the shared root, which registers the common set once; nothing outside `cmd/internal/cli` builds a rendering of a command's result. The runtime environment in `pkg/op` has a result channel of its own, which the control plane keeps for what a command it runs writes ([2.7](2.7-control-plane.md)) | [CheckSharedSetOnRoot] from every root test; golangci-lint's `depguard`, which refuses to import `pkg/result`, or a package below it, outside the shared package's own folder. The runtime's two files say why at the import |
| 4 | `--store` relocates both subdirectories and the run index together | `TestStoreRoot_RelocatesTheWholeStore` in `cmd/internal/cli`; `TestCommandLineScenario` in `cmd/scenario`, where `lore`, `star` and `writ` each read the index of another store |
| 5 | Narration is absent from stdout under every format | `TestCommandLineScenario` for `lore`, `star` and `writ`, and `TestOutputFormats_EveryFormatRenders` for `devlore-test`. Each runs the program under every format and captures both streams. The first compares stdout with what `--silent` gives, byte for byte |
| 6 | Help strings read as published prose; they ship unreviewed | `make docs` and read it, in the flag-changing work |
| 7 | A subcommand group takes no action; it prints help when invoked bare (§3) | [CheckGroupsTakeNoAction], from every root test whose tree satisfies it: writ, lore, devlore-test; star's when #841 lets an extension declare a group |
| 8 | A group refuses a verb it doesn't have, exiting 64 (§3, §9) | every program calls `cli.ValidateCommandLine` before Cobra's `Execute`; `TestValidateCommandLine_*` in `cmd/internal/cli` pin the refusal, the bare group, and the flag that isn't a verb; `TestCommandLineScenario` asks `lore`, `star` and `writ` |
| 9 | Each program exits with the codes of §9 when a script runs it: `64` for a bad flag, an unknown command and a bad `--output`, `65` for a configuration key that doesn't exist | `TestCommandLineScenario` for `lore`, `star` and `writ`; the `TestCLI_Unknown*` tests in `cmd/devlore-test` for its own |

**What checks invariants 1 and 3, and what it misses.** These checks catch a slip. They don't prove that nothing else writes to stdout. The tests are in `cmd/internal/cli`.

1. The linter goes by the import path of a name's package, whatever a file calls that package. It refuses `Stdout` of `os`, `syscall`, `golang.org/x/sys/unix`, `golang.org/x/sys/windows` and `pkg/sink`. It also refuses `Print`, `Printf` and `Println` of `fmt`, and `STD_OUTPUT_HANDLE`, which names stdout to Windows.
2. `TestOutOrStdout_HasOneUser` counts the word `OutOrStdout`, as a name and in a string, in every Go file but the tests, whatever system the file is for. It wants one, in the file of [Emit]. The linter can't tell whose method a call through an interface reaches, but every call spells that word, and so does a look-up of the method by its name. So no other field or function in this repository can have that name. The test misses a name that the code doesn't write out whole, such as `"OutOr" + "Stdout"`.
3. An exception from these rules names its linter and gives a reason. `TestOutputRules_HaveTheseExceptions` lists the line of each, so another one fails until somebody adds it to the list. Each stands at the end of its line, and holds for that line and for code that starts right below the comment. One on the line before a statement, a function or a `package` clause would hold for all of it. Nothing checks whether an exception, from these rules or from others, is still needed.
4. The linter reads the Go files that a plain build for Linux, macOS or Windows includes, on the processor of the machine that runs it. `TestGoFiles_AreWhereTheLinterLooks` compares them with every Go file in the repository but the tests, and fails when the linter leaves one out, whatever the reason. It allows two such files: an example that a test reads, and the code for systems other than those three. Among the files that it reads, the linter passes over tests and generated code, and lets the developer tools of section 2 print what they like: `devlore-docs`, `devlore-index` and `devlore-inventory`. `TestLinterSettings_HoldTheOutputRules` compares every setting in `.golangci.yaml` that bears on these rules with the one it expects, so nobody loosens them there unnoticed.
5. All of them miss a stream that a program reaches by its number or its path, such as `os.NewFile(1, "")` or `/dev/stdout`. They miss what a library from elsewhere writes by itself. They miss what goes through a line that has an exception: `console.New()` and the runtime's own result channel write to stdout for whoever calls them.
6. After an import that gives a package no name, such as `import . "os"`, the first rule misses a method of `Stdout`. Golangci-lint's `revive` refuses such an import.
7. For invariant 3, the linter checks imports and nothing else. It misses a rendering that a command builds by hand, such as a table that it passes to [Emit] as text, and one that it gets from [BuildPipeline].

Invariants 1 to 3 are the ones that prevent regression, because a machine checks them on every change. Invariants 1 and 2
were red when this was written; they went green with #774, #775 and #743, and invariant 1 went red once more
on the shared package's own `config` and `man` commands before #776 closed it. Each checker was shown red on
a fixture before it was trusted.

## 15. Per-app conformance

Since [#743](https://github.com/NobleFactor/devlore-cli/issues/743) closed on 2026-09-03, all four in-scope programs register the common set on their root and consume it everywhere.

| App | Root registers the set | Remaining deviations |
| --- | --- | --- |
| `devlore-test` | **yes** | none |
| `writ` | **yes** | none — #774 routed all 30 stdout sites through the sink |
| `lore` | **yes** | none — #775 routed every stdout site through the sink and fixed #741 |
| `star` | **yes** | none — #743 routed the last eight sites: two Starlark `print` handlers narrate, `docs starlark` is a result, and three unimplemented `key` leaves fail instead of printing a note |
| `devlore-docs` | not in scope | — |

**How `writ` got to "none", recorded because the shape of the defect recurs.** Measured 2026-08-30,
`writ reconcile` was bridged rather than converted: one bool, `cfg.JSONOutput`, read
`outputOptions.Format == "json"` while the report rendered itself. **One of eight formats worked** -- `json`
was real JSON, and `yaml`, `table`, `list`, `csv`, `value`, `none` and `template=BODY` all printed the
byte-identical human dashboard. Three were worse than ignored: `-o none` printed ten lines where its whole
contract is silence, `-o yaml` emitted text a parser fails on at line 1, and `-o template=BODY` neither
rendered the template nor rejected it. The value was never validated
([#754](https://github.com/NobleFactor/devlore-cli/issues/754)): the format string never reached
[FormatterByName], so `writ reconcile -o bogus` printed the dashboard and exited 0. And `--store` was read
nowhere in writ ([#753](https://github.com/NobleFactor/devlore-cli/issues/753)), so
`writ reconcile --store <elsewhere>` reported on the default store as compliance -- the wrong data, silently.

**The shared cause was a flag registered on a root that no leaf consumed.** `root.go` bound the set, so cobra advertised all of it on every command's help; consuming it was a separate act, performed once. Registration without consumption is worse than absence: an absent flag errors and the user tries something else, where a present one that does nothing returns a confident wrong answer.

[#774](https://github.com/NobleFactor/devlore-cli/pull/774) ended both on 2026-08-31, closing #753 and #754:
`BuildReport` returns the report, `runReconcile` hands it to [BuildPipeline] the way `runVerify` already
did, and the bridge went with `status.Execute`'s branch, `presentJSON`, `presentText` and `JSONOutput`.
What pins it now is `report_output_test.go`, which renders the report through all eight formats, and the
scenario suite's `--jq`, `--filter` and `--store` assertions on the real binary.

**`star` didn't lack the convention. It had a second copy of it, and the copy was dead.** `cmd/star/cli` duplicated eighteen exported names from `cmd/internal/cli`, including all ten exit codes and the function that bound the output flags, and at 387 lines against 196 the copy had grown rather than gone stale. But nothing imported it: `main.go` imported `cmd/internal/cli`, and star's root bound no output flags from either package. #743 phase 2 deleted the copy whole ([743-star-adoption.md](../plans/feature/743-star-adoption.md)), and phase 3 moved star's root onto [NewRootCmd].

Its `renderTable` was the exception worth keeping, and it has been kept: [TableFormatter] in `pkg/result`
took star's `text/tabwriter` approach and joined it to the delimited formats' column inference. star's own
version carried a third implementation of column selection, so `cmd/star/cli` was deletable whole rather
than half salvaged, and it was.

**CLI code also lived outside `cmd/`.** Every package under the repository-root `internal/` was imported only
by `cmd/`, and `internal/console` was a Bubble Tea terminal UI there, where nothing prevented a `pkg/` package
from importing CLI presentation. [#742](https://github.com/NobleFactor/devlore-cli/issues/742) moved `console`
and `credentials` under `cmd/internal`, where that import is a compile error; `manifest` and `registry` stay at
root `internal/` on purpose, and each says why in its package comment.

**Adoption once went backwards.** [`extract-output-package.md`](../plans/extract-output-package.md) recorded the output flags at two call sites, `lore inspect` and `writ snapshot`. `writ snapshot` went away as a command, and nothing recorded that the convention lost a user with it. That's the reason for invariant 3: adoption that nobody enforces decays silently.

### A fix to the shared package does not reach every app

Measured 2026-08-31, after the fixes for
[#753](https://github.com/NobleFactor/devlore-cli/issues/753),
[#754](https://github.com/NobleFactor/devlore-cli/issues/754), and
[#755](https://github.com/NobleFactor/devlore-cli/issues/755) landed in `cmd/internal/cli`:

| App | Help wraps (`NewRootCmd`) | `--output` validated, `--store` resolved (the common set) |
| --- | --- | --- |
| `writ` | yes | yes -- registered on the root, so every command |
| `lore` | yes | yes -- registered on the root since #779, so every command |
| `devlore-test` | **yes** | **yes** -- on the shared root since #757 |
| `star` | **yes** | **yes** |

```text
COLUMNS=70, longest flag line
  writ           70
  lore           70
  devlore-test  389   <- unwrapped
  star           65
```

Three different causes, each already tracked:

- `devlore-test` built its root directly rather than through [NewRootCmd], so it had the common set
  and not the help wrapping. #757 moved it onto the shared constructor, the last of the four, and its
  `run` lost a local `--dry-run` that had been shadowing the root's.
- `star` built a bare `cobra.Command` and bound no output flags at all, so nothing from the shared package
  reached it. The duplicate `cmd/star/cli` was the visible symptom and went first
  ([#743](https://github.com/NobleFactor/devlore-cli/issues/743) phase 2); the root moved onto [NewRootCmd]
  in phase 3, which also found three Starlark extension commands binding `--output` and `--format` of
  their own -- the loader now refuses a reserved name.
- `lore` bound the common set on its `inspect` command rather than its root, so every other lore command didn't have the flags at all -- the "1 of 46 commands" measurement. #779 moved the binding to the root.

The lesson generalizes past these three fixes: **a repair in `cmd/internal/cli` reaches exactly the programs
that route through `cmd/internal/cli`.** Registration on a root is what turns one fix into a program-wide
one, and a second copy of the package is what stops it being a suite-wide one.

The convention allows no deviation, and no row of either table has one left. The plan in [`740-cli-output-conventions.md`](../plans/feature/740-cli-output-conventions.md) tracked the work.

## Design decisions

Decisions 1 to 6 came on 2026-08-28, worked interactively against `az`, `docker`, and `kubectl` as prior art. Decisions 7 to 9 followed on 2026-09-02, when `star` moved onto the shared root and its own `config`, `self`, `version` and `docs man` collided with the shared ones. Decision 10 came on 2026-09-11, in the review of the rename of `writ verify`.

1. **`--output` / `-o` selects the rendering** — not `--format`. Five tools were examined:

   | Tool | Rendering flag | Short | Values | "No output" value |
   | --- | --- | --- | --- | --- |
   | `aws` | `--output` | — | json, off, table, text, yaml, yaml-stream | `off` |
   | `az` | `--output` | `-o` | json, jsonc, none, table, tsv, yaml, yamlc | `none` |
   | `docker` | `--format` | — | json, or a Go template | — |
   | `gcloud` | `--format` | — | csv, json, list, none, table, text, value, yaml, + 7 more | `none` |
   | `kubectl` | `--output` | `-o` | custom-columns, go-template, json, jsonpath, name, wide, yaml | — |

   **The split is 3–2, not a rout.** `--output` has `aws`, `az`, and `kubectl`; `--format` has `docker` and
   `gcloud`. `-o` is narrower still — only `az` and `kubectl`.

   **The case for `--output`:** the plurality, and the two tools whose stdout-is-JSON model this suite copied
   most directly (`aws`, `az`) both use it. A user who types `-o json` by reflex is served.

   **The case against, recorded because it is strong:** `--format` is the honest word — it names the
   rendering, not the stream. `gcloud` is this suite's closest structural analog, pairing `--format` with
   `--filter` and projections exactly as we do, and it has no `--output` at all.
   [`cmd/internal/cli/output.go`](../../cmd/internal/cli/output.go) already binds `--format`, so `--output` is
   churn against a near-tie. And the short-form argument is symmetric: binding `-o` strands `gcloud` and
   `docker` users typing `--format`, just as not binding it strands `az` and `kubectl` users typing `-o`.

   **Cost, accepted:** "output" names the stream, not the rendering. That precision is traded for the flag
   users already type.

2. **`--store` names the execution store's root**, and no `--output <file>` exists. An earlier draft of this
   document used `--output` for a *destination*, which would have meant the opposite of what `az` and
   `kubectl` users expect. Naming the store for what it is freed `--output` for decision 1. A result reaches
   a file by shell redirection, because stdout already is one.

3. **`none` joins the formatter set** — a rendering that suppresses stdout while errors still reach stderr,
   for CI that only checks an exit code. Three of the five ship one (`aws` spells it `off`; `az` and `gcloud`
   spell it `none`), and the majority spelling wins. It is a *value*, not a `--quiet` flag, for the same
   reason `--json` is not a flag: a rendering belongs in the rendering flag.

4. **Supersedes the 2026-08-20 devlore-test routing ruling.** That ruling said "results are files, narration
   is stderr, and stdout stays clean", and `devlore-test` routed all three of its payloads to files named for
   the script. It predates the three-stream split and treats one category where there are two: the summary is
   a **result** and belongs on stdout; the definition and trace are **documents** and belong in the store.
   `TestCLI_DefaultsToArtifactFiles` pinned the old behavior and is rewritten, not preserved.

   This is not a convention a program may opt out of. `aws`, `az`, `docker`, and `gcloud` differ on flag
   names, but not on this: the result goes to stdout as machine-readable data, narration goes to stderr as
   human-readable text. Every deviation in this repository is a defect, tracked in §15.

5. **A format needing an argument carries it in the value: `NAME=ARGUMENT`.** The alternative, a sidecar
   flag, gives the format stage two inputs and a mutual-exclusion rule to enforce. `--output template=<body>`
   makes the conflict impossible by construction instead. `kubectl` ships this exact form
   (`-o go-template=`, `-o jsonpath=`, `-o custom-columns=`); gcloud's `NAME[ATTRIBUTES](PROJECTION)` is the
   same idea. Parsing splits on the first `=`.

   Presets stay named rather than becoming arguments: `csv` and `value` are two values a user can guess,
   where `csv=tab` is one value with an argument to look up. gcloud ships the same two names for that
   reason.

6. **Rejected: `--artifacts`, `--document-dir`, `--documents`.** Each was a new word for a concept the code
   already names. [`cmd/internal/cli/store.go`](../../cmd/internal/cli/store.go) has called it the execution
   store since it was written, and `writ secret`'s help already says so to users. A fifth synonym for one
   concept is how `graph` and `receipt` came to be inverted in `devlore-test`
   ([#738](https://github.com/NobleFactor/devlore-cli/issues/738)).

7. **The shared root's commands are one set on all four programs, and a program's additions attach beneath
   them.** `star config` keeps `show` and `sync` beside the shared `get`, `set` and the rest; a second
   command named `config` was the alternative, and cobra reaches only the first. Uniformity is the
   requirement, not a preference: the same rule was applied to `self` the same day
   ([#780](https://github.com/NobleFactor/devlore-cli/issues/780)).

8. **No usage text on an error.** Cobra's default prints the usage block after every error; two programs
   had opted out on their own roots and two had not. The dump makes sense only for a bad flag or an unknown
   subcommand, and only if it were context-aware and specific, which it is not. So it is off, once, on the
   shared root, for every error. A rejected refinement: keep it for invalid invocations by switching it off
   in the pre-run; the ruling was that even there it is noise.

9. **`man` is the one route to man pages.** `star docs man` and `star docs markdown` went; `star docs
   starlark` stayed as star's own. Same shape as 7: the shared route, plus what only that program has.

10. **The store's documents are addressed by workflow, through a shared-root `workflow` group.** The store is
    one store for all four programs and its documents are named on disk by checksum alone, so the index is the
    only place a person's name for a document exists, and reading it is the shared root's job, not one
    program's. `workflow list` and `workflow verify` come from [NewRootCmd]; selectors default to the invoking
    program; a path operand remains the form for a document from outside the store. The noun is `workflow`, not
    `document`: the selection is by workflow, and `--kind` picks which of its documents. `document` was
    weighed as the generic and declined for the same reason `--format` was: the less precise word.

## 16. Divergences from clig.dev

**Machine-readable output.** clig.dev recommends a `--json` flag; this suite uses `--output json`. A boolean
cannot express yaml, csv, or template. Five formats behind five booleans is five flags and an ambiguity the
moment two are passed.

**Plain output.** clig.dev recommends `--plain`; here that is `--output csv` or `--output value`, by the
same argument. Plain is a rendering, so it is a format value.

**TTY-adaptive output.** clig.dev encourages adapting output to a terminal. This document **rejects** that for
the result stream: a pipeline whose data changes when observed is unreproducible. Narration adapts to a TTY
(§10); results never do.

**A query language rather than a template engine.** clig.dev does not take a position; the prior art splits
cleanly. `aws` and `az` ship JMESPath as `--query`, `gcloud` ships projections and transforms, and none of the
three has a template engine. `kubectl` and `docker` have templates and no query language -- docker's
`--format` *is* the template. Nobody ships both, because they solve one problem.

This suite uses `gojq`, which is strictly more capable than JMESPath and more widely known than gcloud's
projection syntax. `template=<body>` exists for text layout a query cannot express, and is deliberately the
only argument-taking format.

**A third stream.** clig.dev describes two streams. This suite has three, because a workflow engine produces
durable artifacts that are neither the answer to a question nor progress narration. Documents go to the store
(§6), and no clig.dev guidance is contradicted by their existence — it simply does not cover them.

**A confirmation reads a piped answer.** clig.dev says "If `stdin` is not an interactive terminal, skip prompting
and just require those flags/args", as `gh` and the Azure CLI do. This suite's confirmations do as docker's do
instead (§10, ruled 2026-10-19): the answer is read from stdin whether or not it is a terminal, and no answer is
No. A script that pipes `y` keeps working, and a script that pipes nothing changes nothing.

Everything else follows clig.dev, and where this document is silent, clig.dev is the answer.

[BuildPipeline]: ../../cmd/internal/cli/output.go
[CheckGroupsTakeNoAction]: ../../cmd/internal/cli/invariants.go
[CheckNoOwnOutputFlag]: ../../cmd/internal/cli/invariants.go
[CheckSharedSetOnRoot]: ../../cmd/internal/cli/invariants.go
[cli.ValidateCommandLine]: ../../cmd/internal/cli/groups.go
[Emit]: ../../cmd/internal/cli/output.go
[ExitCode]: ../../cmd/internal/cli/output.go
[ExitWith]: ../../cmd/internal/cli/output.go
[FormatterByName]: ../../pkg/result/selection.go
[HasHeaders]: ../../pkg/result/delimited.go
[NewRootCmd]: ../../cmd/internal/cli/root.go
[Pipeline.Emit]: ../../pkg/result/pipeline.go
[RunInteractive]: ../../cmd/internal/cli/interactive.go
[TableFormatter]: ../../pkg/result/table.go
[VerifyReport]: ../../cmd/internal/cli/verify.go
