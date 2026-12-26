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

`make generate` runs `star` for each provider that changed, then writes the inventory. Every build and every test does this first. A provider has changed when one of these has:

- A Go file of the provider, but not a test that you wrote.
- A Go file of another package in this module that `star` reads for the provider. These are the packages that the provider imports, directly or through others. All providers import `pkg/op`, so a change there counts for each of them. A package that only one system needs counts when the provider has a file for that system alone, or when a name means something else there. The names of another provider's actions don't count, because they're only constants.
- `star`'s generator, or `go.mod`.

It counts as changed, too, when another `star` generated its code last. `make --jobs=8 generate` generates the code of eight providers at the same time.

The Makefile finds a provider by its `provider.go`, and a package that has only resources, such as `mem`, by its `resource.go`. It finds one that has lost both by the code that `star` generated for it.

`make pkg/op/provider/<name>` generates the code of one provider, and `make cmd/star/provider/<name>` that of one of `star`'s own.

`star` writes a constant with the name of each action to `action_names.gen.go`, beside `provider.go`, and the rest to the `gen` folder. Each [other type that it announces](#types-that-star-announces) gets a file of its own there. `star` deletes a file that the package no longer needs, and all of its files when the package has neither a provider nor a resource any more.

`star` replaces and deletes only its own files. It knows them by the comment before the `package` line. An interrupted run can leave an empty file. So one with a name that `star` uses counts as well, and `make generate` deletes it. When you or another generator wrote a file whose name `star` needs, it says so, and changes nothing.

make and `star` look at a file again right before they delete or replace it. They leave it alone when another program has written it by then.

`star` reads the files in the provider's folder that Go compiles for macOS, Linux or Windows. So it leaves out the tests, the folders below, and a file that a build constraint keeps out of the programs, such as `//go:build ignore`. It doesn't read its own output either. The generated code is the same for every system, so `star` refuses a package that would need different code for one of them, such as a package with a method for Windows alone.

Go itself says what each name in these files means, an imported one included, so `star` needs the `go` command. An imported package can have files for one system alone, too. So `star` reads your package again for each system where one of its names means something else. At a syntax error, and at a mistake in a declaration, `star` names the place, and changes nothing. Before `star` writes the generated code, Go's type checker reads it with your declarations, for each of these systems. When the generated code has a mistake, `star` names the place, and changes nothing. That happens when the package has no `NewProvider`, for example, or when it uses the name of an action for something else. `star` leaves the bodies of your functions, the values of your variables, and the mistakes in imported packages to the build.

`star` contains the code that it generates, so a change can leave one that doesn't build or start. That happens when you remove or rename a method, for example, because the generated code still names it. It also happens when a merge leaves a conflict in generated code. Then another `star` has to generate the code:

- The one that you installed, with `make generate STAR=$HOME/.local/bin/star`. It can be too old for this tree's generator. Then its error names what it lacks, and `star self upgrade` installs a newer release, if there is one.
- One that you saved earlier, with `make star-lkg`, after `make check` had passed. make uses it from then on, and says so, until you delete `build/star.lkg`.

When a conflict begins before the comment by which `star` knows its files, `star` takes the file for somebody else's. Delete that file first.

On Windows, `make generate` writes only the inventory, because `star` isn't reliable there. A build there uses the committed code.

## Methods that star announces

`star` announces the exported methods of the struct, except for these:

- The ones that the framework calls itself: `Attr`, `AttrNames`, `Freeze`, `Hash`, `Pack`, `ResolveAttr`, `String`, `Truth`, `Type` and `Unpack`.
- Each one whose name begins with `Compensate`, because it undoes what an action did.
- `<Method>Planned`, which says at plan time what `<Method>` returns. Without a `<Method>`, `star` announces it like any other.
- The ones that the struct only has because it embeds a type, such as those of `op.ProviderBase`.

A script and a workflow both get every announced method, unless [a directive of the struct](#provider-struct-directives) names one of the two.

An action that a run can undo returns a receipt. The method that the receipt names undoes it, or else `Compensate<Method>` does. Both the action and that method take an `*op.ActivationRecord` first, and any other method can. The engine fills it in, so nobody who calls the method gives it. `star` checks this for a receipt whose type has the name `Receipt`. The engine checks it for every receipt when a program starts.

The record has the run's context. A method can't ask for a `context.Context` itself, because neither a script nor the engine gives it one. The same goes for any other type with the methods of a context, whatever its name is, and whichever package declares it. It also goes for a pointer, a list, a map or a channel of such a type, and for a type that embeds one or has one as a type argument. `star` refuses a method with such a parameter.

Any other struct can have a context in one of its fields, because whoever calls the method can leave the field out.

`star` also refuses a method with type parameters, because nobody who calls it can choose the types.

The same rules hold for the methods of a type that a method returns.

The rules about contexts and type parameters hold for the exported methods of a resource, too. Of those, `star` announces each one that takes parameters, all of them with a name, and returns one value, which an error can follow. It leaves out the ones that the framework calls itself.

## Types that star announces

A script can also call the methods of other types. `star` announces these types of the package:

| Type | How `star` finds it |
| --- | --- |
| A resource `T` | The package has its constructor, `Discover<T>`, which takes an `*op.RuntimeEnvironment` and an `any`, and returns the resource and an error |
| A type with exported methods, besides those that the framework calls itself | A method of the provider, or of another type in this table, returns a pointer to it, alone or with an error. `star` leaves out a type with type parameters |
| A type with a property | One of its methods has the directive [`+devlore:property`](#method-directives) |

`star` refuses a type that breaks one of these rules, and says why:

1. The type has a name that Go exports, or an alias with such a name, because the generated code is in a package of its own.
2. A resource, or a type with a property, has no type parameters.
3. The provider and the resources are types that the package itself defines. An alias won't do, because the framework names them by the type behind it.
4. A resource `T` is an exported interface over a struct that Go doesn't export. `star` looks for the struct by its name, which is `T` with a small first letter, and reads the resource's methods there. The engine checks [the rest of the shape](../architecture/4.3-resource-registration.md) when a program starts.
5. Go compiles the type's file on every system, and no other type needs it. So `star` refuses `TableWindows`, for example, because Go compiles `table_windows.gen.go` on Windows alone.

A type called `<Method>Planner` isn't announced by itself. `star` names it as the planner of that method, and the first two rules hold for it, too.

The engine checks more when a program starts, such as that a planner has the methods of `op.Planner`, and that no parameter has the name `options`. The generated tests fail for a provider that breaks one of these rules, and give the reason.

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

`star` reads them on the methods of the provider, and of a type that a script gets from a method. On a resource's method, they change nothing.

## Adding a new provider

1. Create `pkg/op/provider/<name>/provider.go`. It needs a `Provider` struct that embeds `op.ProviderBase`, and its constructor, `NewProvider`.
2. Add [methods that `star` announces](#methods-that-star-announces), and their directives.
3. Write unit tests in the package, and a fixture that calls the methods from a script, `cmd/devlore-test/devloretest/data/test_<name>.star`.
4. Run `make test`.
5. Add the provider to the [catalog](../architecture/3.5-provider-catalog.md), and write its design. [Action namespaces](../architecture/3-operation-namespaces.md) has the rules for both the code and the names.
