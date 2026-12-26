---
title: "Status of action namespaces"
updated: 2026-12-26
---

<a id="status-operation-namespaces"></a>

# Status of action namespaces

This page records which parts of [action namespaces](3-operation-namespaces.md) exist. All of them do, and the document agrees with the code.

<a id="completion"></a>

## 1. Parts and their state

| Part | State |
| --- | --- |
| A provider announces its surfaces, its placement and what each method takes and claims | Built |
| Two files of blank imports, the inventory, link every announced provider into the programs | Built. Since [#1006](https://github.com/NobleFactor/devlore-cli/issues/1006), a file can import `pkg/op` by any name |
| Each action's name is a constant that the compiler checks | Built |
| An action that a run can undo takes the activation record first, and so does its companion | Built. `star` checks it for a receipt whose type has the name `Receipt`, and `op.NewMethod` checks it for every one |
| No method takes a `context.Context` | Built with [#1006](https://github.com/NobleFactor/devlore-cli/issues/1006). `star` checks the Go type of each parameter |
| Go's own rules decide which files belong to a package, what a name in them means, and whether the generated code compiles | Built with [#1006](https://github.com/NobleFactor/devlore-cli/issues/1006) |
| Scripts and workflows call an announced method by the names in the document | Built. Since [#1006](https://github.com/NobleFactor/devlore-cli/issues/1006), `star` makes these names with the engine's own function |
| make generates a provider's code again when one of its own files changes, or one of a package in this module that `star` reads for it. `star` deletes its files that a provider no longer needs, and all of them when a package has lost both its provider and its resources. It changes no file of anyone else, unless that file is empty and has a name that `star` uses | Built with [#1006](https://github.com/NobleFactor/devlore-cli/issues/1006) |

<a id="document-discrepancies"></a>

## 2. Differences from the code

None, as of 2026-12-26.

<a id="outstanding-work"></a>

## 3. Open work

One package, `elevator`, has a provider that nothing announces. [#679](https://github.com/NobleFactor/devlore-cli/issues/679) removes it, and [#1116](https://github.com/NobleFactor/devlore-cli/issues/1116) builds its successor.
