---
title: "Stopping writ, lore or star undoes what the run changed"
issue: https://github.com/NobleFactor/devlore-cli/issues/1266
status: draft
created: 2026-12-24
updated: 2026-12-24
documents:
  - kind: Design of a run
    path: docs/architecture/2.2-phase-execution.md
  - kind: Design of scopes
    path: docs/architecture/2.4-hermeticity-guarantees.md
  - kind: Design of the encryption provider
    path: docs/architecture/3.5.13-encryption-provider.md
  - kind: Design of the recovery site
    path: docs/architecture/5.3-recovery-site.md
  - kind: Design of commands
    path: docs/architecture/6.3-command-execution.md
  - kind: Design of the command line
    path: docs/architecture/10-command-line-interface.md
---

# Plan: stopping writ, lore or star undoes what the run changed

## 1. Summary

Press Ctrl-C while `writ deploy` is changing files, and the half-made changes stay. After this change, the program lets the command that's running finish, undoes the changes, says so, and exits with status 1. The same happens on SIGTERM, when the terminal closes, when the reader of the program's output goes away, and when a step crashes. It holds for writ, lore and star. The programs catch the signals, and the workflow engine acts on them. Each scope and each package is a run of its own, so a stop undoes the run that it interrupts and starts no other.

One pull request on `fix/1266-stopping-undoes-the-run` makes the change. It closes [#1275](https://github.com/NobleFactor/devlore-cli/issues/1275), [#1277](https://github.com/NobleFactor/devlore-cli/issues/1277) and [#495](https://github.com/NobleFactor/devlore-cli/issues/495). It completes six of the nine boxes of [#1266](https://github.com/NobleFactor/devlore-cli/issues/1266), which stays open for two more changes:

1. An operation over several scopes or packages rolls back as a whole.
2. A journal on disk lets the next command undo a run that `kill -9` or a power cut ended.

## Issue 1266

On 2026-12-23 the Owner ruled that every exit from an operation undoes all of its changes. The graph executor does that when a step fails. It never learns that the program itself has to stop, because only `self upgrade` catches a signal.

## Issue 1275

A rollback deletes a secret that an earlier deploy had placed, because the decryption writes over the file and keeps no copy. Today that needs a failed deploy. With this change, Ctrl-C during a deploy would do it too. On 2026-12-24 the Owner approved fixing the two together.

## Issue 1277

A secret that's also a template leaves its decrypted text in the trace of every deploy, and a copy in the recovery site. Four steps handle such a file, and the trace records the text that passes between them. The change for #1275 replaces those steps, so it fixes this as well.

## Issue 495

The decryption ignores the policy for a file that's in its way: stop, skip or replace. Writing through the file provider, which #1275 needs for its archive, applies that policy.

## 2. What the tests showed

These ran on 2026-12-24 on macOS with Go 1.27.5, the deploys on develop at `2ca9fa59`.

| Question | Answer |
| --- | --- |
| Does a second Ctrl-C end a program that's cleaning up? | Not with `signal.NotifyContext` |
| What happens when the reader of the output goes away? | The program ends on the spot. If it has asked for SIGPIPE, the write fails instead, and the program goes on |
| Do the program's children then ignore SIGPIPE too? | Not when the program asks for the signal. They do when it ignores the signal |
| Does Ctrl-C end the command of an undo as well? | Yes, unless the command has a process group of its own |
| Does a failed or stopped deploy lose secrets? | Yes, in all three cases tried (#1275). Five of five deploys that stopped right after their first secret deleted it |
| Does a deploy leave a secret's text anywhere else? | Not an ordinary secret's. The text of a secret that's also a template is four times in each trace and once in the recovery site (#1277) |

Three facts come from reading the code. An undo gets the run's own context, which a stop has canceled, so one that needs a command can't start it (`pkg/op/helpers.go`). The rollback can begin while a command still runs, because `op.Run` returns at once (`pkg/op/broker_run.go`). A panic in a step ends the program without a rollback (`pkg/op/node.go`).

## 3. Requirements

1. Ctrl-C, SIGTERM and SIGHUP stop a run. On Windows, Ctrl-C, Ctrl-Break and closing the console window do.
2. A further signal doesn't cut the rollback short. In a command that runs no graph, a second one ends the program at once.
3. When a write to standard output or standard error fails because nobody reads it any more, the run stops as for a signal.
4. A stopped operation starts no further step, scope or package.
5. A command that's running when the stop comes finishes, whichever account it runs under (section 5.1).
6. The rollback starts after the running step has finished, and undoes that step too. The rollback's own commands also run to their end.
7. A panic in a step fails that step, and the run rolls back. A panic in an undo fails that undo, and the others still run.
8. The program says that it stopped and what it undid, and exits with status 1. The trace records `stopped` with the condition that the run had reached, which is `healthy` after a clean stop. When an undo fails, it records `compensation_failed`, as design 2.2 has it.
9. The rollback restores what was there before the run wrote a secret: the old file with its content and permissions, or no file where there was none. A deploy doesn't write a secret that hasn't changed.
10. After `writ deploy` or `writ upgrade`, no trace holds a secret's text. Once a run has completed, the recovery site holds no copy of an earlier secret that the run replaced. It keeps a person's own file.
11. A secret follows the same policy for occupied targets as every other file.
12. The program answers a signal at once. It says that it caught the signal, which command it waits for, with its process ID, and that it then undoes the run. After each further signal, it says so again.

## 4. How it works

1. **One place catches signals.** `cli.Execute` replaces the direct call of cobra in the four programs. It makes a context that ends with the first signal. While a graph runs or rolls back, further signals don't end the program. In every other command, the second one does. For each signal, it writes the line of requirement 12 to standard error, and asks the executor which command is running. `self upgrade` loses its own copy. The commands that start from `context.Background()` take the program's context instead: `adopt`, `migrate`, lore's planning and star's environment.
2. **A closed output.** The program asks for SIGPIPE and doesn't use it. Results and narration go through `pkg/sink`. It reports the first write that fails with a broken pipe, and that ends the same context. Two steps of `flow` write to standard error themselves, and go through `pkg/sink` as well from now on.
3. **Commands.** A stop reaches no command. `pkg/process` starts each one in a process group of its own on all three systems, so the terminal's Ctrl-C doesn't reach it either. PowerShell steps, which start their program directly today, go through it too. The run's environment gets a context that a stop doesn't end (`context.WithoutCancel`), and the commands of a step or an undo use that one. A command's own time limit stays, such as the 30 minutes of package and service commands.
4. **The step that's running.** It finishes with all of its commands, and keeps what its undo needs. A service restart, for example, stops the service and then starts it, and a stop between the two would leave the service down. The executor looks for a stop between steps, as it does today. Then it starts no other step, and rolls back. When one item of `flow.gather` fails, the others stop in the same way.
5. **Panics.** The executor recovers in five places: around a step, around an undo, and in the goroutines for `flow.gather`, for package managers and for a command's output. Each turns the panic into an error with its stack, which `--verbose` shows.
6. **Long steps without a command.** Unpacking an archive looks for a stop before each entry, and `appnet.download` breaks off. Both keep what their undo needs.
7. **Scripts in star.** When the context ends, star cancels each Starlark thread, so an endless loop stops too.
8. **`writ migrate` on a terminal.** Its screen reads Ctrl-C as a key. While the graph runs, that key ends the context. The screen then shows the same line, and closes after the rollback.
9. **Secrets.** `encryption.decrypt_sops_file` and `encrypt_file` write through the file provider, which applies the policy for occupied targets, archives the old file and restores it. When the content and the permissions are already there, they write nothing. One more step, `encryption.render_sops_file`, decrypts a secret that's also a template, renders it in memory, and writes the result once. It gives back the file that it wrote, never the text. As for every other file, `writ deploy` still checks for occupied targets before the run.
10. **Archives of secrets.** The record of the last deployment holds the digest of each secret that writ placed, and writ hands that digest to the step. The step marks its archive only when the replaced file has it. So a person's own file, or a secret that they changed, stays in the recovery site. After the last step, the executor looks for a stop once more, and then the recovery site deletes the marked archives. From then on a stop comes too late, and the run completes. If an archive can't go, the run ends as `completed × degraded`, and the program names the file. When the next pull request of #1266 makes a whole operation roll back, the deletion moves to the end of the operation.

## 5. Choices

### 5.1 A running command finishes

On 2026-12-24 the Owner ruled that a stop never cuts a command off: the one that's running finishes, and the rollback follows. So a package manager never ends halfway, which could leave records that no undo repairs. Design 6.3 had said that a cancel ends a command with everything it started. That stays the rule for one case, a command that reaches its own time limit.

The program then waits as long as the command needs, and without end for one that hangs and has no time limit. A person who won't wait can end the command from another terminal, by the process ID that the program shows. The rollback then starts. The Owner also asked that the program say at once that it caught the signal, so that nobody keeps pressing Ctrl-C (requirement 12).

### 5.2 The others

| Choice | Reason | Alternative |
| --- | --- | --- |
| Ask for SIGPIPE instead of ignoring it | Children inherit an ignored signal, and then behave differently in pipes | Ignoring it takes one line less |
| Exit status 1 | Design 10 gives 1 to every failure without a code of its own | 130 for Ctrl-C, as shells report it. That needs a change to design 10 |
| One step for a secret that's also a template | Text that never leaves a step can't reach the trace | Marking values as secret in every provider covers more. [#1280](https://github.com/NobleFactor/devlore-cli/issues/1280) owns that design |

## 6. Evidence

| Box of #1266, issue or requirement | Test |
| --- | --- |
| SIGINT and SIGTERM during `writ deploy` (box 1) | A scenario with the real programs deploys 500 links, copies, templates and secrets, and removes others. It sends the signal at 25 different moments. Each time, the content, permissions, links and folders of the home are as before, and the record names the same files with the same digests, or the deploy has finished. The stopped run's own plan and trace stay in the store as history, as design 1 has it |
| A second SIGINT (box 2, requirement 2) | The same, with a second and a third signal during the rollback. A command that runs no graph ends at the second one |
| Output to a pipe that closes (box 3) | The same, with a reader that leaves after the first line, for standard output and for standard error |
| A step that panics (box 5) | Unit tests with a panic in a step, in an undo, in one item of `flow.gather` and in a package manager. The scenario has a step that panics |
| The rollback undoes a package installation (box 6) | A stand-in package manager on `PATH` installs a package, a later step waits, and the signal comes. Afterwards the machine no longer has the package |
| lore and star, and Linux, macOS and Windows (box 8) | The scenario runs for the three programs in CI on all three systems |
| Requirements 5 and 6, and section 5.1 | A stand-in `sudo` runs a command that enables a service. Meanwhile, SIGINT comes to the terminal's whole process group, and in a second case SIGTERM to the program alone. The command finishes, and the rollback disables the service. A restart runs both of its commands. On Windows, a command finishes after Ctrl-Break |
| Requirement 12 | The scenario reads standard error while a slow command runs. The line comes within a second of the signal, names the command, and comes again after each further signal |
| Requirement 8 | A stop whose undo fails, and one after a step had degraded the run. The trace records each as design 2.2 has it |
| #1275 | The three cases of the issue, the same for `writ upgrade`, and for a secret that's also a template. Before the run, the target holds an earlier secret, a file of the user's, a link, or nothing. A deploy without a change leaves each secret's file as it was, its time included. After a deploy that replaces a changed secret, the recovery site doesn't hold the old one. It does hold a file of the user's that a secret replaced |
| #1277 | Two deploys and an upgrade. The secret's text is in no file of the store or the recovery site. A template with an error leaves the target as it was, and its text is in no file and no message |
| #495 | A decryption onto an occupied target, under each of the three policies |

## 7. Design impact

1. **2.2** says what stops a run, and that each undo runs to its end. Today it says that a unit that's still running gets canceled and not undone. From now on, that unit finishes, and the rollback undoes it with the others.
2. **2.4** says that a stop starts no further scope. What it says about a scope that fails changes with the next pull request of #1266.
3. **3.5.13** describes the three steps and their undo, and drops the gap that #495 tracks.
4. **5.3** says when the recovery site deletes the archive of a secret. How long it keeps every other archive stays with [#1254](https://github.com/NobleFactor/devlore-cli/issues/1254).
5. **6.3** records the ruling of section 5.1, and that every command has a process group of its own. What ends a command at its own time limit stays with what's still to build: the signal to the group, the grace, the job object on Windows, and the resource limits. [#1165](https://github.com/NobleFactor/devlore-cli/issues/1165) owns those.
6. **10** says what Ctrl-C and a closed pipe do, for the person who uses the programs, and shows the line that they read.

The status files beside them follow.

## 8. Risks and limits

1. Windows ends a program about five seconds after its console window closes, and every system ends what's still running when it shuts down. A long command or rollback can't finish in that time. The journal of the last change covers it.
2. Windows package and service commands don't go through `pkg/process` yet, so Ctrl-C still reaches them and can end them halfway. [#527](https://github.com/NobleFactor/devlore-cli/issues/527) owns that.
3. Some steps have no undo, whatever stops the run: a shell or PowerShell command, `function.call`, `git.checkout` and `git.pull`. Whether a plan may hold one is a decision for the Owner on #1266.
4. For eight more kinds of step, the undo leaves a change behind or does the wrong thing. A failed step sets that off today, and with this change so does a stop. [#1279](https://github.com/NobleFactor/devlore-cli/issues/1279) lists them.
5. A step that panics can't report what it had already changed. The rollback undoes every step before it, and the program names the step that panicked.
6. A command in its own process group can't read from the terminal. Design 10 already forbids that for every command of a graph.
7. Traces and archives that earlier deploys wrote keep what they hold. A person who has deployed a secret that's also a template deletes them by hand.
8. A secret file that nobody has encrypted still deploys as plain text. [#1276](https://github.com/NobleFactor/devlore-cli/issues/1276) owns that.

## 9. Phases

- [ ] Phase 1: the secrets. The three steps, the marked archives, and the tests of #1275, #1277 and #495.
- [ ] Phase 2: the executor. The context that a stop doesn't end, the step that's running, and the panics.
- [ ] Phase 3: the commands. A process group of their own on the three systems, the PowerShell steps, and the line that says what the program waits for.
- [ ] Phase 4: the programs. Signals, a closed output, star's scripts and the screen of `writ migrate`.
- [ ] Phase 5: the scenario, the designs, the status files and the guides.

Each phase is a commit that passes `make check`. The Developer estimates two to three hours of its own time for all five. Tests on the Mac take about half of it, and three rounds of GitHub's checks, at 14 minutes each, most of the rest. The review and the audit come on top. Phase 3 is the least certain, because its Windows part runs only on GitHub.
