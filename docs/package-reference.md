---
title: "Package reference"
updated: 2026-12-26
---

# Package reference

This page says what each Go package of this repository is for, in one line. `go doc <package>` shows what a package declares, and the [package hierarchy](package-hierarchy.md) shows how the packages build on each other. The packages called `gen`, which `star` generates for the providers, aren't here.

## The framework

Every program builds on the packages in `pkg`.

| Package | Purpose |
| --- | --- |
| `pkg/application` | The handle that each program gives to the engine, with its name, its flags and its configuration |
| `pkg/assert` | Checks of what always has to hold in the code |
| `pkg/devconfig` | The model behind the programs' [configuration](architecture/configuration.md) |
| `pkg/document` | YAML and JSON files, read and written |
| `pkg/fsroot` | A root that file access can't leave, and the [paths](architecture/4.4-root-path-triad.md) below it |
| `pkg/gitignore` | Lists of files without the ones that `.gitignore` names |
| `pkg/iox` | Small functions for input and output |
| `pkg/op` | The engine: graphs and their executor, receipts and recovery, the catalog of resources, and the control plane of a run |
| `pkg/op/claimcheck` | The check that a method does what its `+devlore:claim=` directive promises |
| `pkg/op/inventory` | The generated imports that link the engine's providers into a program |
| `pkg/op/provider` | What the engine's providers share |
| `pkg/op/provider/<name>` | The engine's providers, which the [catalog](architecture/3.5-provider-catalog.md) lists |
| `pkg/op/server` | The HTTP/2 listener for the control plane of a run |
| `pkg/op/starlarkbridge` | The bridge between Go and Starlark: receivers, the converter and the invoker |
| `pkg/platform` | The model of a platform, with its [package managers](architecture/3.4-platform-package-managers.md) |
| `pkg/process` | Other programs, run with their output as narration and results |
| `pkg/result` | The main output of a program: its filters, its formats and its sink |
| `pkg/selector` | The platform of the host, and the choice of folders by [selectors](guides/selectors.md) |
| `pkg/signing` | Signatures of [graphs and traces](architecture/5-graph-trace-integrity.md), made and verified |
| `pkg/sink` | Where output goes, such as standard output, standard error or a file |
| `pkg/sops` | Files that SOPS encrypts, through the library `getsops` |
| `pkg/status` | The [narration](architecture/2.8-eventing-infrastructure.md) for a person who watches a program work |
| `pkg/xdg` | The XDG base folders, below the user's home folder on every system |

## What the programs share

Only the packages below `cmd` can import those in `cmd/internal`.

| Package | Purpose |
| --- | --- |
| `internal/manifest` | Package manifests, read and checked |
| `internal/registry` | Access to the registry, devlore-registry |
| `cmd/internal/cli` | The command line: its shared commands, the store of graphs and traces, the index of runs, and the terminal |
| `cmd/internal/config` | The configuration of `lore` and `writ` |
| `cmd/internal/console` | The interactive screens of a guided workflow |
| `cmd/internal/credentials` | Credentials in the system's keychain, or in a file where there is none |
| `cmd/internal/devlore` | The folders that the programs share, below the XDG base folders |
| `cmd/internal/e2e` | The harness for [tests with a language model](architecture/7.2-e2e-testing.md) |
| `cmd/internal/lorepackage` | The packages that `lore` installs, and their registry |
| `cmd/internal/model` | Access to the [language models](architecture/7.1-llm-integration.md) of several vendors |

## The products

The main packages `cmd/lore`, `cmd/star` and `cmd/writ` start the commands in these.

| Package | Purpose |
| --- | --- |
| `cmd/lore/lore` | The commands of `lore`, and what runs a package |
| `cmd/lore/lore/onboard` | Package manifests made from wiki pages and setup scripts |
| `cmd/star/star` | The commands of `star` |
| `cmd/star/config` | The configuration of `star` and its extensions |
| `cmd/star/extension` | What loads the extensions of `star`, and runs their scripts |
| `cmd/star/extensions` | The extensions that every `star` contains |
| `cmd/star/inventory` | The generated imports that link the providers into `star` |
| `cmd/star/provider/<name>` | The providers that only `star` has: `commands`, `config`, `goast`, `lint`, `setup`, `shellcheck`, `staranalysis`, `starcode`, `starcomplexity`, `starindex` and `starstats` |
| `cmd/star/provider/goast/doctaxonomy` | The form of a documentation comment, which `goast` enforces |
| `cmd/star/provider/goast/gosource` | Which files make up a Go package, and which program generated a file, for `goast` and `devlore-inventory` |
| `cmd/star/provider/lint/starlint` | The check that each `plan` call in a script names an action |
| `cmd/writ/writ` | The commands of `writ` |
| `cmd/writ/writ/adopt` | The plan for files that `writ` takes into a layer |
| `cmd/writ/writ/decommission` | The removal of files that `writ` deployed |
| `cmd/writ/writ/deploy` | Deployments, planned and run |
| `cmd/writ/writ/identity` | The age identities that open secrets |
| `cmd/writ/writ/layer` | The registration of a layer, and the place of its working tree |
| `cmd/writ/writ/migrate` | The move of existing configuration files to `writ` |
| `cmd/writ/writ/readback` | What `writ` has deployed, from its stored graphs and traces |
| `cmd/writ/writ/reconcile` | What should be there, where it comes from, and what's missing or different |
| `cmd/writ/writ/secret` | Secrets, encrypted in a layer |
| `cmd/writ/writ/segment` | The segments that choose the folders of a layer |
| `cmd/writ/writ/snapshot` | The files of a layer at one commit, in a worktree of their own |
| `cmd/writ/writ/tree` | The tree of files to deploy |
| `cmd/writ/writ/upgrade` | Deployed copies, renewed from their sources |

## The tools

These programs serve development, and `make install` leaves them out.

| Package | Purpose |
| --- | --- |
| `cmd/devlore-docs` | Writes the command line reference |
| `cmd/devlore-index` | Writes the indexes of the registry's knowledge |
| `cmd/devlore-inventory` | Writes the two inventories, for the engine and for `star` |
| `cmd/devlore-test` | Starts the harness that plans and runs graphs from scripts |
| `cmd/devlore-test/devloretest` | The commands of that harness |
| `cmd/scenario` | The scenarios that belong to no single program |
