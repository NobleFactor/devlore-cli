// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"go/ast"
	"go/types"
	"maps"
	"path/filepath"
	"slices"

	"github.com/NobleFactor/devlore-cli/cmd/star/provider/goast/gosource"
)

// region UNEXPORTED METHODS

// region Behaviors

// Fallible actions

// sameOn finds the systems on which the names in packages mean the same as on the loader's own system.
//
// An imported package can declare a type for Windows in one file and for the other systems in another. It can also give
// a type a method on one system alone. So the systems have to agree on each file that has a say in what the names mean.
//
// Parameters:
//   - `reader`: finds the files of the imported packages.
//   - `systems`: the systems to choose from.
//   - `packages`: the packages with the names, as the loader read them.
//
// Returns:
//   - `[]string`: those of the systems on which the names mean the same.
//   - `error`: what [gosource.Reader.Builds] fails with.
func (l *loader) sameOn(reader *gosource.Reader, systems []string, packages ...*loadedPackage) ([]string, error) {

	needed := l.needs(packages)
	decisive := map[string][]string{} // the names of files, by import path
	for object := range needed {
		importPath := object.Pkg().Path()
		decisive[importPath] = append(decisive[importPath], filepath.Base(places.File(object.Pos()).Name()))
	}

	for _, importPath := range slices.Sorted(maps.Keys(decisive)) {
		listed, names := l.listed[importPath], decisive[importPath]
		for _, name := range listed.IgnoredGoFiles {
			file := listed.file(name)
			if file == nil || changesMeaning(file, l.loaded[importPath].found.Scope(), needed) {
				names = append(names, name)
			}
		}
		builds, err := reader.Builds(listed.Dir, func(name string) bool { return !slices.Contains(names, name) })
		if err != nil {
			return nil, err
		}
		own := slices.IndexFunc(builds, func(build gosource.Build) bool {
			return slices.Contains(build.Systems, l.system)
		})
		systems = slices.DeleteFunc(slices.Clone(systems), func(system string) bool {
			return !slices.Contains(builds[own].Systems, system)
		})
	}
	return systems, nil
}

// Actions

// needs finds the declarations in imported packages that decide what the names in packages mean.
//
// A declaration rests on those that it names, and a type on its methods too. The body of a function has no say, and the
// loader doesn't read it. Neither has Go's own library a say, because none of its types is a context, or a resource, on
// some systems alone.
//
// Parameters:
//   - `packages`: the packages with the names, as the loader read them.
//
// Returns:
//   - `map[types.Object]bool`: true for each function, method, type, variable and constant that has a say.
func (l *loader) needs(packages []*loadedPackage) map[types.Object]bool {

	var open []types.Object
	for _, one := range packages {
		open = slices.AppendSeq(open, maps.Values(one.meanings.Uses))
	}

	needed := map[types.Object]bool{}
	for len(open) > 0 {
		object := open[len(open)-1]
		open = open[:len(open)-1]
		if needed[object] || object.Pkg() == nil {
			continue
		}
		home := l.loaded[object.Pkg().Path()]
		if home == nil || home.declared[object] == nil || slices.Contains(packages, home) {
			continue
		}

		needed[object] = true
		ast.Inspect(home.declared[object], func(node ast.Node) bool {
			if name, ok := node.(*ast.Ident); ok && home.meanings.Uses[name] != nil {
				open = append(open, home.meanings.Uses[name])
			}
			return true
		})
		if _, ok := object.(*types.TypeName); !ok {
			continue
		}
		if named, ok := object.Type().(*types.Named); ok {
			for method := range named.Methods() {
				open = append(open, method)
			}
		}
	}
	return needed
}

// endregion

// endregion

// region HELPER FUNCTIONS

// changesMeaning reports whether a file has a say in what names mean on a system that compiles it.
//
// Go leaves the file out on the system that somebody has read the package for. Elsewhere it has a say when it gives a
// method to a type that is needed, or when it gives one of Go's own names another meaning. An alias counts too, because
// it can stand for such a type in the receiver of a method.
//
// Parameters:
//   - `file`: the file.
//   - `scope`: what the package declares without it.
//   - `needed`: the declarations that decide what the names mean, from needs.
//
// Returns:
//   - `bool`: whether it has a say.
func changesMeaning(file *ast.File, scope *types.Scope, needed map[types.Object]bool) bool {

	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		var names []*ast.Ident
		switch t := node.(type) {
		case *ast.BlockStmt:
			return false
		case *ast.FuncDecl:
			if t.Recv != nil {
				found = found || needed[receiverOf(t, scope)]
				return false
			}
			names = append(names, t.Name)
		case *ast.TypeSpec:
			found = found || t.Assign.IsValid()
			names = append(names, t.Name)
		case *ast.ValueSpec:
			names = t.Names
		}
		found = found || slices.ContainsFunc(names, func(name *ast.Ident) bool {
			return types.Universe.Lookup(name.Name) != nil
		})
		return !found
	})
	return found
}

// receiverOf finds the type that a method belongs to.
//
// Parameters:
//   - `method`: the method, in a file that the scope lacks.
//   - `scope`: what the method's package declares without that file.
//
// Returns:
//   - `types.Object`: the type's name, or nil when the scope lacks the type, too.
func receiverOf(method *ast.FuncDecl, scope *types.Scope) types.Object {

	name := ""
	for _, receiver := range method.Recv.List {
		ast.Inspect(receiver.Type, func(node ast.Node) bool {
			if first, ok := node.(*ast.Ident); ok && name == "" {
				name = first.Name // The others are the names of its type parameters.
			}
			return name == ""
		})
	}
	declared := scope.Lookup(name)
	if declared == nil {
		return nil
	}
	t := types.Unalias(declared.Type())
	if pointer, ok := t.(*types.Pointer); ok {
		t = types.Unalias(pointer.Elem())
	}
	if named, ok := t.(*types.Named); ok {
		return named.Obj()
	}
	return nil
}

// endregion
