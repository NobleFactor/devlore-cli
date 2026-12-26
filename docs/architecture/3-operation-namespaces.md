---
title: "Action namespaces"
updated: 2026-12-26
---

# Action namespaces

An action namespace is one Go package with a provider: a struct whose methods do the work. This document is part of [the architecture](index.md). It says how to add a namespace, which rules its methods follow, and how scripts and workflows call them. The [guide to providers](../guides/provider-development.md) has the directives and the development loop, and the [status record](3-operation-namespaces.status.md) says which parts exist.

## 1. Problem and goals

The engine finds the methods of a provider by Go's reflection, which knows no names of parameters. And a program has only the packages that something imports. So each provider needs an announcement with these names, and each program needs a list of the providers. When people keep both by hand, a mistake shows only when a program starts. That's why `star` writes the announcement from the Go code, and a second program writes the list.

This table has the goals, and what ensures each one:

| Goal | What ensures it |
| --- | --- |
| A namespace needs one Go package, and nobody adds it to a list | make finds the packages of the providers, and a program writes the list that links them |
| A method has one name for every script, workflow and saved graph | One function makes that name, for the engine and for `star` |
| A mistake stops `star`, the compiler or a test, and not a program that someone runs | Go's type checker reads the code before `star` writes any, and `star` generates tests of each announcement |
| The code in git is what `star` generates | The quality gate generates all of it, and compares the two |
| `star` changes no file that someone else wrote | A comment in each generated file names the program that wrote it |

<a id="architecture-overview"></a>

## 2. Context and scope

The engine is the package `pkg/op`. A planner assembles a sealed `op.Graph`, an `op.GraphExecutor` runs it, and receipts and a trace record what happened. The [execution graph](2-execution-graph.md), [typed slots](2.1-typed-slots.md) and [phase execution](2.2-phase-execution.md) explain each part.

The engine's namespaces are in `pkg/op/provider/<namespace>/`, and the ones that only `star` has are in `cmd/star/provider/<namespace>/`. The name of the folder is the namespace. It comes first in the name of each action, such as `file.link`, and in each call, such as `plan.file.link(...)`. The [provider catalog](3.5-provider-catalog.md) lists them all.

## 3. Components

| Part | What it does | Where to find it |
| --- | --- | --- |
| Provider | Does the work of its actions | `provider.go`, in the namespace's folder |
| Generated code | Announces the provider and its types to the engine | `action_names.gen.go` in the same folder, and the files in its folder `gen` |
| `star` | Writes the generated code from the Go code | `star/extensions/com.noblefactor.devlore.Actions/`, and the provider `goast` in `cmd/star/provider/goast/` |
| Inventory | Links each announced package into the programs | `cmd/devlore-inventory/` writes `pkg/op/inventory/` for the engine's providers, and `cmd/star/inventory/` for `star`'s own |
| make | Runs `star` for each provider whose code isn't up to date, and then the inventory's program | `Makefile` |
| Engine | Takes each announcement as a program starts, and refuses one that breaks its rules | `pkg/op` |

### 3.1 The generated files

`star` writes these files:

| File | What it holds |
| --- | --- |
| `gen/provider.gen.go` | The announcement, `op.AnnounceProvider(...)`. It has the provider's surfaces and placement, its constructor, and for each method the names of its parameters with their defaults, its claims and its planner |
| `gen/<resource>.gen.go` | The announcement of one resource type |
| `gen/<type>.gen.go` | The announcement of a type of the package that has methods, when an announced method returns a pointer to it, or when one of its own methods is a property |
| `action_names.gen.go` | A constant for each action's name, such as `docker.Pull` for `docker.pull`, so that the compiler checks the names. Only a provider that reaches workflows has it |
| `gen/*.gen_test.go` | Tests that the announcement has every method, on each surface that the provider reaches |

`star` replaces and deletes only its own files. It knows them by the comment before the `package` line, which names their generator. An interrupted run can leave an empty file, so one with a name that `star` uses counts as well, and `make generate` deletes it. make and `star` look at a file again right before they delete or replace it, and leave it alone when another program has written it by then. When another generator or a person wrote a file whose name `star` needs, it says so, and changes nothing. It deletes a file that the package no longer needs, and all of its files when the package has neither a provider nor a resource any more.

### 3.2 How star reads a package

`star` reads the package as Go compiles it for each system that the programs run on. So Go's own rules decide which files belong to the package, and what a name in them means, an imported one included. `star` asks the `go` command for the packages, and Go's type checker for the types. An imported package can have files for one system alone, too, so `star` reads the package again for each system where one of its names means something else. The generated code is the same for every system, and `star` refuses a package that would need another one somewhere.

Before `star` writes anything, the type checker reads the generated code with the declarations of the package, for each of these systems. `star` changes nothing when one of these declarations or the generated code has a mistake, and names the place of each one. It leaves the bodies of functions and the values of variables to the build, because these can need a name that `star` is about to write. It leaves the mistakes in imported packages to the build, too.

### 3.3 The inventory

The inventory's program looks for the packages whose own code can call `op.AnnounceProvider` or `op.AnnounceResource` when a program starts, and Go's type checker says which function a name stands for. The call of a method leads to that method alone. Once a value gets into an interface or to another package, each method of its type can run, so the program counts them all. It does the same when the type of a value depends on another package, because it reads only the code of the package at hand. So it can list a package whose call never happens, such as one behind a condition that never holds. It misses no call that the package's own code makes.

The program first reads every file that Go compiles, and stops at a syntax error, so that no package gets lost without a word. It leaves out what `star` generated for a provider that's gone, because that code doesn't build any more.

It writes a file of blank imports, `inventory.gen.go`, for the engine's providers and another one for `star`'s own. These link each announced package into the programs.

<a id="adding-a-new-namespace"></a>

<a id="checklist"></a>

## 4. Development workflow

These steps add a namespace.

<a id="step-1--write-the-provider"></a>

### 4.1 Write the provider

Create `pkg/op/provider/<namespace>/provider.go`. This example has one action, and the method that undoes it:

```go
// Package docker provides container actions.
package docker

// Provider provides container actions.
type Provider struct {
    op.ProviderBase
}

// NewProvider creates a provider for a runtime environment.
func NewProvider(runtimeEnvironment *op.RuntimeEnvironment) *Provider {
    return &Provider{ProviderBase: op.NewProviderBase(runtimeEnvironment)}
}

// Pull pulls a container image.
func (p *Provider) Pull(
    activationRecord *op.ActivationRecord,
    image string,
) (Resource, *Receipt, error) {
    // Pull the image, and return it with a receipt that names it.
}

// CompensatePull removes the image that the receipt names.
func (p *Provider) CompensatePull(
    activationRecord *op.ActivationRecord,
    receipt *Receipt,
) error {
    // Remove the image.
}
```

These rules hold for every provider:

1. The struct embeds `op.ProviderBase`. Its constructor, `NewProvider`, takes the `*op.RuntimeEnvironment`, which a method finds with `p.RuntimeEnvironment()`.
2. An action that a run can undo takes an `*op.ActivationRecord` as its first parameter, and so does each method that undoes one. Every other method can take one. The engine fills it in, and no caller gives it. No parameter is a `context.Context` or another type with its methods, or a pointer, a list, a map or a channel of them, or a type that embeds one or has one as a type argument, because neither the engine nor a caller has one to give. `star` refuses such a parameter, whatever name its type has, and whichever package declares it.
3. An action that a run can undo returns a receipt. The engine undoes it through the compensating action that the receipt names, as the methods of `file` do when they share `CompensateFileMutation`. Otherwise it calls `Compensate<Method>`.
4. An announced method has no type parameters, because no caller can choose the types.
5. A resource type is an exported interface over a struct that Go doesn't export. The struct has the same name with a small first letter. The type has a constructor, `Discover<Type>`, that takes the runtime environment. [Resource registration](4.3-resource-registration.md) explains all of this. A package that has only resources, such as `mem`, needs no provider.

The [guide to providers](../guides/provider-development.md#types-that-star-announces) says which other types `star` announces, and which it refuses.

<a id="step-2--make-generate"></a>

### 4.2 Generate its code

`make generate` runs `star` for each provider whose code isn't up to date, and then the inventory's program. The code of a provider depends on the provider's own Go files, on those of the other packages in this module that `star` reads for it, on `star`'s generator, and on `go.mod`. It doesn't depend on the names of another provider's actions, which are only constants. `star` reads all packages that the provider imports, directly or through others, for one system, and again for each system that has a file of the provider alone, or where a name means something else. It gives make the list of these packages, and make generates the code again when one of their files changes, comes or goes. A package that only another system needs has no say, because no name that the provider uses leads to it.

`star` contains the code that it generates, so a change can leave a tree whose `star` doesn't build. `make star-lkg` saves one that works as the last known good `star`. It generates the code from then on, and a broken tree can't strand that code.

<a id="step-3--test"></a>

### 4.3 Test it

1. Unit tests in the package call the methods directly, with a runtime environment of their own. For an action that a run can undo, a test also undoes it.
2. A fixture, `cmd/devlore-test/devloretest/data/test_<namespace>*.star`, plans a graph with the announced methods, runs it, and checks what it did.
3. A test of the engine that needs an action of its own announces a provider in the test's file, and gets the action from `op.ReceiverRegistry().BuildAction(...)`. The integration test of `pkg/op/server` does that.

<a id="step-4--document"></a>

### 4.4 Document it

Give the provider a row in the [provider catalog](3.5-provider-catalog.md), and a design of its own beside this one, `3.5.x`, with a status record. The design names the test of each method.

## 5. Interfaces

<a id="provider-method-contracts"></a>

### 5.1 What a method returns

What a method returns decides its kind. `op.NewMethod` refuses every other combination.

| Kind | Returns | Example |
| --- | --- | --- |
| Action | Nothing | `ui.Note` |
| Fallible action | `error` | `pkg.Update` |
| Function | `T` | `file.Join` |
| Fallible function | `(T, error)` | `file.Exists` |
| Compensable function | `(T, *Receipt, error)`, or `(T, *op.RecoveryStack, error)` with a receipt for each item | `file.Link`, `pkg.Install` |

<a id="return-value-the-object-of-the-action"></a>

### 5.2 The object of the action

The first value that a method returns is the object of the action: the thing that it acted on.

| Method | What it returns |
| --- | --- |
| `file.Link` | The symbolic link that it made |
| `file.WriteText` | The file that it wrote |
| `pkg.Install` | The packages that it installed |
| `service.Start` | The service that it started |
| `git.Clone` | The repository that it cloned |
| `file.Exists` | Whether the path exists |

Return the resource itself, and not a value that comes from it. A checksum, for example, belongs to the resource and the receipt.

<a id="the-starlark-surface"></a>

### 5.3 Calls from scripts and workflows

A script calls `<namespace>.<method>(...)`, and the method runs at once. A workflow calls `plan.<namespace>.<method>(...)`, which adds a step that runs later. The [plan provider](3.5.3-plan-provider.md) has the details.

A provider reaches both, unless its directive `+devlore:surface=` names one of them, `script` or `workflow`. The directive `+devlore:placement=promoted` leaves the namespace out of the calls. So `flow` has `plan.subgraph(...)` and `plan.gather(...)`, and `ui` has `note(...)` in a script and `plan.note(...)` in a workflow. A script's runtime can also refuse single methods, by [what each one claims](3.6-method-classification.md).

A method can have a planner, which builds what a call adds to the graph. It's a type of the same package that implements `op.Planner`, with the name `<Method>Planner`. Each method of the [flow provider](3.5.2-flow-provider.md) that runs other steps, such as `gather`, has one.

<a id="naming-conventions"></a>

## 6. Names that all parts share

| What | Its name | Example |
| --- | --- | --- |
| Go method | `<Method>` | `Provider.WriteText` |
| Action | `<namespace>.<method>` | `file.write_text` |
| Constant for an action's name | `<package>.<Method>` | `file.WriteText` |
| Compensating action | `<namespace>.compensate_<method>` | `file.compensate_file_mutation` |
| Call in a script | `<namespace>.<method>(...)` | `file.write_text(...)` |
| Call in a workflow | `plan.<namespace>.<method>(...)` | `plan.file.write_text(...)` |

Go has the form `WriteText`. Scripts, workflows and saved graphs have the form `write_text`. One function makes the second from the first, for the engine and for `star`: `op.CamelToSnake`. It knows the letters of every alphabet. A capital after a digit begins a word, so `Read2Files` becomes `read2_files`.
