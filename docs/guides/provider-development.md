---
title: "How to create and modify providers"
description: "How to create and modify providers in devlore-cli"
tool: "devlore"
category: "tutorial"
order: 10
---

# How to create and modify providers

A provider is a Go package with a `Provider` struct. `star` reads the struct and [its methods](#methods-that-star-announces), and writes the code that announces them to the engine. A script then calls an announced method as a function, and a workflow runs it as an action.

The engine's providers are in `pkg/op/provider/<name>/`, and the ones that only `star` has are in `cmd/star/provider/<name>/`.

## Development loop

1. Edit `provider.go`: add or change methods of the `Provider` struct.
2. Update the tests.
3. Run `make test`. It generates the code of what changed, then runs all tests.
4. Fix what fails, and repeat.

<a id="makefile-rules"></a>

## Code generation

`make generate` runs `star` for each provider that changed, then writes the inventory. Every build and every test does this first. A provider has changed when one of its Go files, `star`'s generator or `go.mod` has, or when another `star` generated its code last. The Makefile finds a provider by its `provider.go`, and a package that has only resources, such as `mem`, by its `resource.go`. It finds one that has lost both by the code that `star` generated for it.

`make pkg/op/provider/<name>` generates the code of one provider, and `make cmd/star/provider/<name>` that of one of `star`'s own.

`star` writes the names of the actions to `action_names.gen.go`, beside `provider.go`, and the rest to the `gen` folder. Each type of resource gets a file of its own there, and so does each type with methods that a method of the provider returns. `star` deletes a file of its own that the package no longer needs, and all of them when the package has neither a provider nor a resource any more. It knows its own files by the comment before the `package` line, so it deletes nothing that you or another generator wrote.

`star` reads the Go files in the provider's folder, except for the tests, and none in the folders below it. At a syntax error in a file that you wrote, it names the place, and changes nothing.

`star` contains the code that it generates, so a change can leave one that doesn't build or start. That happens when you remove or rename a method, for example, because the generated code still names it. It also happens when a merge leaves a conflict in generated code. Then another `star` has to generate the code:

- The one that you installed, with `make generate STAR=$HOME/.local/bin/star`. It can be too old for this tree's generator. Then its error names the function that it lacks, and `star self upgrade` installs a newer release, if there is one.
- One that you saved earlier, with `make star-lkg`, after `make check` had passed. make uses it from then on, and says so, until you delete `build/star.lkg`.

On Windows, `make generate` writes only the inventory, because `star` isn't reliable there. A build there uses the committed code.

## Methods that star announces

`star` announces the exported methods of the struct, except for these:

- The ones that the framework calls itself: `Attr`, `AttrNames`, `Freeze`, `Hash`, `Pack`, `ResolveAttr`, `String`, `Truth`, `Type` and `Unpack`.
- `Compensate<Method>`, which undoes what `<Method>` did.
- `<Method>Planned`, which says at plan time what `<Method>` returns.

A script and a workflow both get every announced method, unless [a directive of the struct](#provider-struct-directives) names one of the two.

An action that a run can undo returns a receipt, and `Compensate<Method>` undoes it. Both take an `*op.ActivationRecord` first, and any other method can. The engine fills it in, so nobody who calls the method gives it.

The record has the run's context. A method can't ask for a `context.Context` itself, because neither a script nor the engine gives it one. The same goes for a pointer, a list, a map or a channel of contexts, and for a type that embeds one. Two checks find such a parameter:

1. `star` refuses it, whatever name the package's own files give it.
2. `make test` fails for one that `star` can't see, because its type comes from another package. A test looks at the Go type of each parameter that the engine announces.

A struct can have a context in one of its fields, because whoever calls the method can leave the field out.

The same rules hold for the methods of a type that a method returns, and for the methods of a resource.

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
| `+devlore:property` | Turns a method into a property. A script reads `config.get`, for example, and doesn't call it. The method takes nothing from its caller, and returns a value, which an error can follow |

## Adding a new provider

1. Create `pkg/op/provider/<name>/provider.go`. It needs a `Provider` struct that embeds `op.ProviderBase`, and its constructor, `NewProvider`.
2. Add [methods that `star` announces](#methods-that-star-announces), and their directives.
3. Write unit tests in the package, and a fixture that calls the methods from a script, `cmd/devlore-test/devloretest/data/test_<name>.star`.
4. Run `make test`.
5. Add the provider to the [catalog](../architecture/3.5-provider-catalog.md), and write its design. [Action namespaces](../architecture/3-operation-namespaces.md) has the rules for both the code and the names.
