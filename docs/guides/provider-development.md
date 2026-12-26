---
title: "How to create and modify providers"
description: "How to create and modify providers in devlore-cli"
tool: "devlore"
category: "tutorial"
order: 10
---

# How to create and modify providers

A provider is a Go package with a `Provider` struct. Each exported method of that struct becomes a function that a script calls, and an action that a workflow runs. The engine's providers are in `pkg/op/provider/<name>/`, and the ones that only `star` has are in `cmd/star/provider/<name>/`.

`star` reads the struct and its methods, and writes the code that announces them to the engine.

## Development loop

1. Edit `provider.go`: add or change methods of the `Provider` struct.
2. Update the tests.
3. Run `make test`. It generates every provider's code, then runs all tests.
4. Fix what fails, and repeat.

<a id="makefile-rules"></a>

## Code generation

`make generate` runs `star` for every provider, then writes the inventory. Every build and every test does this first. The Makefile finds a provider by its `provider.go`. A package that has only a resource, such as `mem`, needs its folder in the `PROVIDERS` of the Makefile.

`make pkg/op/provider/<name>` generates the code of one provider.

`star` writes the names of the actions to `action_names.gen.go`, beside `provider.go`, and the rest to the `gen` folder. Each type of resource gets a file of its own there, and so does each type with methods that a method of the provider returns.

`star` contains the code that it generates, so a change can leave one that doesn't build or start. Run `make star-lkg` after `make check` passes. That saved `star` then generates the code, and make says so, until you delete `build/star.lkg`.

On Windows, `make generate` writes only the inventory, because `star` isn't reliable there. A build there uses the committed code.

## Provider struct directives

A directive is a line in the documentation comment of the struct:

```go
// Provider shows messages to the person who runs a script or a workflow.
//
// +devlore:placement=promoted
type Provider struct {
    op.ProviderBase
}
```

| Directive | Values | Without it |
| --- | --- | --- |
| `+devlore:surface=` | `script`, `workflow` | The methods reach both |
| `+devlore:placement=` | `qualified`, `promoted` | `qualified` |

<a id="how-surface-and-root-become-roles"></a>

### What `surface` and `placement` do

`+devlore:surface=` limits a provider to one surface. In a script, a call runs the method at once. In a workflow, a call adds a step, which runs later. Two providers have this directive. `flow` has `workflow`, because its methods only make sense inside a workflow. `plan` has `script`, because nothing plans the planner.

The directive covers the whole provider. A script's runtime can also refuse single methods, by what each one claims. The [design of method claims](../architecture/3.6-method-classification.md) explains when.

`+devlore:placement=promoted` leaves the provider's name out of its calls, on every surface that the provider reaches. `ui` has it, so a script calls `note(...)`, and a workflow has `plan.note(...)`. Use it for names that read better by themselves.

## Method directives

These go in the documentation comment of a method:

```go
// WriteBytes writes content to a file.
//
// +devlore:defaults mode={{ umask 0o666 }}, user="", group=""
//
// +devlore:claim=sandboxed
```

| Directive | Purpose |
| --- | --- |
| `+devlore:defaults` | Makes each parameter that it names optional, with the default given. A name without a value, such as `name=`, has no default |
| `+devlore:claim=` | States what the method promises: `deterministic`, `idempotent` or `sandboxed` |
| `+devlore:property` | Turns a method without parameters into a property. A script reads `config.get`, for example, and doesn't call it |

## Adding a new provider

1. Create `pkg/op/provider/<name>/provider.go`. It needs a `Provider` struct that embeds `op.ProviderBase`, and its constructor, `NewProvider`.
2. Add methods. `star` finds the exported ones by itself. `Compensate<Method>` isn't an action of its own, because it undoes what `<Method>` did. Both take an `*op.ActivationRecord` first, and so does each method that needs the run's context.
3. Run `make test`.
