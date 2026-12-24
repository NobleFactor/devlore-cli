---
title: "Manage Environments"
description: "Deploy, reconcile, upgrade, adopt, and decommission configuration projects"
tool: "writ"
category: "tutorial"
order: 2
---

# Manage Environments

This guide covers the lifecycle of an environment under writ: deploying
projects, handling occupied targets, reconciling the machine against the
record, upgrading copied files, adopting files you already have, and
decommissioning what writ deployed.

Every operation acts on **the record**: the receipts writ writes to its store as it runs. A deploy replaces the record and removes the files it no longer plans, an upgrade updates it, a decommission removes what it names, and reconcile compares the machine against it. The record is the desired state; your layer checkout is only what a deploy reads.

## Deploy projects

A bare `writ deploy` deploys the implicit set: the reserved `common` project,
configuration that applies everywhere, plus one project per registered layer
repository, named for the repository. With the base layer registered from
`noblefactor-ops`, the team layer from `devlore-cli` and the personal layer from
`personal`, a bare deploy overlays `common`, `noblefactor-ops`, `devlore-cli`
and `personal` from every layer that carries them, each with its platform
variants. Naming a project adds it, and the record remembers it: a later bare
deploy keeps every project the current deployment put in place.

```bash
writ deploy
writ deploy noblefactor
writ deploy noblefactor thenobles
```

There is never anything to add for `common`. Naming an implicit project, naming a project twice, or naming one no
registered layer carries is refused. The projects you name apply left to right, after the implicit ones and those the
record held, so with `writ deploy noblefactor thenobles` a file in `thenobles` beats the same file in `noblefactor`
within a layer; see [Selectors](/guides/selectors/#which-directories-apply-and-in-what-order). The deploy says which
projects were implicit, which the record already held, and which you named.

Each `writ deploy` invocation is one deployment. Its receipts are the record
until the next deploy replaces it.

### Occupied targets

When a target already exists and isn't what the record says writ wrote, the `--conflict` policy decides. An occupant is writ's own when it matches the record: a symlink whose literal endpoint leads to the recorded source, resolved or dangling, or a file whose content is the recorded as-deployed content. A link left dangling by a file that moved between layers is therefore still writ's own, and a plain deploy re-points it.

```bash
# Refuse when a target is occupied, listing the occupants (the default)
writ deploy noblefactor

# Archive each occupant to the recovery site, then write; restorable
writ deploy --conflict=replace noblefactor

# Leave each occupant alone, name the targets, and deploy the rest
writ deploy --conflict=skip noblefactor
```

Every policy updates writ's own files. With `skip`, writ neither places nor records anything at a target it leaves, so no later deploy takes your file for writ's own.

The directory that a file goes into is a target too. If you keep that directory elsewhere and link it back, your link is in the way: `stop` names it, `skip` leaves out the files that go into it, and `replace` archives your link and makes a directory in its place. A link higher up a file's path isn't in the way. Deploy follows it, and places the file inside the directory that your link leads to.

### Files a deploy stops placing

When a file leaves a layer, the next deploy removes the link or the copy writ placed for it, and each directory the removal leaves empty. The same goes for the files of a layer you unset, and of a custom segment you leave out of this deploy. Writ removes a file only while it stands as writ made it, and archives it to the recovery site, `~/.devlore/recovery`, first. The deploy lists what it removes, and `--dry-run` shows it beforehand.

A deploy doesn't remove these files:

- A file you changed: a link you re-pointed or replaced, or a copy you edited. The deploy lists it, and writ stops tracking it.
- A file in a directory that you moved and linked back, if the link is absolute or leads out of your home. Writ can't follow such a link. The deploy lists the file, and writ stops tracking it.
- With `--allow-dirty`, a file whose source you haven't committed yet, such as one you just adopted.

When writ removes the last file in a directory you keep elsewhere, it leaves your link to that directory in place.

Deploy refuses to run while it can't read a registered layer, because its folder moved, for example. It names the layer. Bring the folder back, or [unset the layer](/guides/writ/repositories/#registering-repositories).

On a Mac, writ can't archive a system file. When one leaves its layer, the deploy of the system files fails and names the file, while the files under your home still deploy. Delete the file yourself, and deploy again.

### Uncommitted changes

A deploy reads a layer at its committed state. When a layer's working tree
has uncommitted changes, deploy refuses so the record never names content git
does not have. To deploy anyway:

```bash
writ deploy --allow-dirty noblefactor
```

### Custom segments

Set a custom segment's value for one run with `--segment` (for example `--segment ROLE=desktop`). The segment must be
declared in configuration first; an undeclared segment or value is refused. See
[Platform Awareness](/guides/writ/platform-awareness/#custom-segments).

### Dry run

Preview what writ would do without making changes:

```bash
writ deploy --dry-run noblefactor
```

## Reconcile

Reconcile compares the machine against the record and reports every deployed
entry in one of six words. The report comes from the store, never from a
directory scan, so it lists what the current deployment put in place and
nothing else.

```bash
# Report everything the current deployment put in place
writ reconcile

# Report one project
writ reconcile noblefactor

# The report as JSON, and the drifted entries alone
writ reconcile -o json
writ reconcile -o json --jq '[.entries[] | select(.state != "linked" and .state != "copied")]'
```

The six words, and the command that repairs each:

| State | Meaning | Repair |
|-------|---------|--------|
| `linked` | The symlink is as recorded, and leads to a file or a directory that exists | — |
| `copied` | The copied file is as recorded and its source's content is as recorded | — |
| `absent` | The record says a target is there and it is not | `writ deploy` |
| `changed` | The target is there but is not what the record says: not the recorded symlink, or a copy whose content moved | `writ deploy` for a link; `writ upgrade --force` for a copy |
| `dangling` | The source the record names does not resolve: a link whose referent is gone, or a copy whose source is gone | `writ deploy` |
| `stale` | The deployed file is as recorded, and its source's content has moved on | `writ upgrade` |

Reconcile reports and leaves the machine as it found it; you run the repair it
names.

### Exit status

The exit status is the answer, so a script can gate on it the way it gates on
`git diff --exit-code`:

| Exit | Answer |
|------|--------|
| `0` | Deployed and clean: every entry is `linked` or `copied` |
| `1` | Deployed and drifted: at least one entry is `absent`, `changed`, `dangling` or `stale`; the report says which |
| `66` | Never deployed: the store has no current deployment to compare against, because nothing has been deployed or it was decommissioned |

Reconcile is valid only after a deployment. Before one there is nothing to
compare against, and the answer is not-found rather than an empty report.

## Upgrade copied files

A symlink always points at its source and needs no upgrading. Copied files —
expanded templates and decrypted secrets — are what a deploy produced from a
source at the time, and when the source moves on, reconcile reports them
`stale`. Upgrade regenerates them:

```bash
# Regenerate every copied file
writ upgrade

# Regenerate one project's copied files
writ upgrade noblefactor

# Also regenerate copies you edited locally (reconcile reports them `changed`)
writ upgrade --force
```

Without `--force`, a copy that differs from what the record says is left
alone with a warning, since the difference may be your own edit.

## Adopt files you already have

Adopt moves a file you already have into a project directory and leaves a
symlink in its place, so it deploys like everything else. The project is
named by `--project`; the scope is inferred from the item's location — under
your home directory the item is adopted into `Home/`, elsewhere into
`System/`.

```bash
# Adopt a single file into the personal layer
writ adopt --project noblefactor ~/.zshrc

# Adopt several
writ adopt --project noblefactor ~/.zshrc ~/.bashrc ~/.config/nvim/init.lua

# Adopt a directory recursively
writ adopt --project noblefactor ~/.config/nvim

# Adopt into the team layer
writ adopt --layer team --project shared ~/.editorconfig

# On Debian or Ubuntu, adopt a file for Debian and every distribution descended
# from it: it lands under noblefactor.Debian
writ adopt --project noblefactor --platform Debian ~/.config/apt.conf
```

`--platform` takes a suffix as a directory name reads it after the project: one word of this machine's chain, then its
architecture, then declared segment values (`Unix`, `Linux`, `Debian`, `Darwin`, `Windows`, `Debian.arm64`, and so
on); see [Platform Awareness](/guides/writ/platform-awareness/). The suffix must pass the
[selector grammar](/guides/selectors/#the-grammar) and name this machine, so adopt never creates a directory the next
deploy refuses or skips: on Ubuntu, `Debian` is accepted, and `Fedora`, `Linux.Debian` and `arm64.Debian` are refused.
An adoption is recorded like a deploy, so the adopted link is writ's own from then on and reconcile reports it. Adopt
therefore needs a current deployment to record into; on a machine that has never deployed, deploy first.

### Adopt from a lore receipt

After installing software with lore, adopt the generated configuration:

```bash
writ adopt --from-receipt
writ adopt --from-receipt ~/.local/state/lore/receipts/2026-01-19T14:32:07.yaml
```

This reads the lore receipt and moves the packages manifest and any generated
configuration files into your environment repository.

## Decommission

Decommission removes what the record says a project put in place — nothing
more, because the inventory comes from the record, never from a directory
scan. Symlinks are unlinked; a target you replaced with a real file is refused,
not deleted. Copied files are archived to the recovery site before removal, so
the removal is restorable.

```bash
writ decommission noblefactor
writ decommission noblefactor thenobles

# Also remove parent directories the removal left empty
writ decommission --prune noblefactor
```

## Migrate an existing dotfiles repository

`writ migrate` analyzes an existing dotfiles repository — GNU Stow, chezmoi,
hand-written scripts — and produces a plan for bringing it into writ's layered
structure, using a language model for the classification:

```bash
# Produce the plan without changing anything
writ migrate --dry-run ~/dotfiles

# Review the plan, then run it: the layer directory becomes a symlink to
# ~/dotfiles (the default, --link)
writ migrate ~/dotfiles

# Or move the content into the layer directory and remove the source
writ migrate --move ~/dotfiles
```

### Choosing the model provider

By default, writ uses [Ollama](https://ollama.ai) for local inference. To use
a cloud provider, set the model flags or their environment variables:

```bash
# GitHub Models (free with a GitHub account)
DEVLORE_MODEL_PROVIDER=github DEVLORE_MODEL_API_KEY=$(gh auth token) \
  writ migrate ~/dotfiles

# Anthropic
writ --model-provider=anthropic --model-api-key=sk-... migrate ~/dotfiles
```

See [writ migrate](/cli/writ/migrate/) for every option.
