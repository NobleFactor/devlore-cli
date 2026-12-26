// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/NobleFactor/devlore-cli/cmd/star/provider/goast/gosource"
)

var (
	// places knows the files of every package, because a mistake in one package can name a place in another.
	places = token.NewFileSet()

	// shared holds the packages of other modules, by system and folder. They don't change while a program runs.
	shared sync.Map
)

// loader lets Go's type checker read packages as Go compiles them for one system.
//
// Of an imported package it reads what the importing one can see. So neither a mistake in the body of a function counts
// there, nor a package that only such a body uses and that isn't there yet.
type loader struct {
	system string                    // the system, such as linux/arm64
	listed map[string]listedPackage  // what the go command says about each package, by import path
	loaded map[string]*loadedPackage // the packages, by import path, with nil for one that isn't complete yet
}

// region UNEXPORTED METHODS

// region Behaviors

// Fallible actions

// contextType reads the interface context.Context.
//
// Returns:
//   - `*types.Interface`: the interface.
//   - `error`: why the package context has none.
func (l *loader) contextType() (*types.Interface, error) {

	found, err := l.load("context")
	if err != nil {
		return nil, err
	}
	if declared := found.Scope().Lookup("Context"); declared != nil {
		if t, ok := declared.Type().Underlying().(*types.Interface); ok {
			return t, nil
		}
	}
	return nil, errors.New("the package context declares no interface Context")
}

// list asks the go command about a package, about those that its files import, and about all that these need.
//
// It asks about the package context as well, because a parameter can be a context without any import of that package.
//
// Parameters:
//   - `folder`: the package's folder.
//   - `files`: the files.
//
// Returns:
//   - `string`: the package's import path.
//   - `error`: why the go command failed. A package that it can't find is no reason.
func (l *loader) list(folder string, files []*ast.File) (string, error) {

	arguments := []string{
		"-e", "-deps",
		"-json=Dir,Error,GoFiles,IgnoredGoFiles,ImportMap,ImportPath,Match,Module,Name,Standard", "--", ".", "context",
	}
	for _, file := range files {
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return "", err
			}
			arguments = append(arguments, importPath)
		}
	}
	found, err := gosource.List(folder, l.system, arguments...)
	if err != nil {
		return "", err
	}

	own := ""
	l.listed, l.loaded = map[string]listedPackage{}, map[string]*loadedPackage{}
	for decoder := json.NewDecoder(bytes.NewReader(found)); ; {
		var listed listedPackage
		if err := decoder.Decode(&listed); errors.Is(err, io.EOF) {
			return own, nil
		} else if err != nil {
			return "", err
		}
		l.listed[listed.ImportPath] = listed
		if slices.Contains(listed.Match, ".") {
			own = listed.ImportPath
		}
	}
}

// load reads an imported package.
//
// Parameters:
//   - `importPath`: its import path.
//
// Returns:
//   - `*types.Package`: the package. Go's compiler reports the mistakes in it.
//   - `error`: why there is none.
func (l *loader) load(importPath string) (*types.Package, error) {

	if importPath == "unsafe" {
		return types.Unsafe, nil
	}
	if found, begun := l.loaded[importPath]; found != nil {
		return found.found, nil
	} else if begun {
		return nil, errors.New("it imports itself through other packages")
	}
	listed := l.listed[importPath]
	if len(listed.GoFiles) == 0 {
		return nil, errors.New(cmp.Or(listed.Error.Err, "Go finds no files for it"))
	}

	l.loaded[importPath] = nil
	key := [2]string{l.system, listed.Dir}
	if known, ok := shared.Load(key); ok && !listed.Module.Main {
		if loaded, ok := known.(*loadedPackage); ok && l.hasImportsOf(loaded.found) {
			l.loaded[importPath] = loaded
			return loaded.found, nil
		}
	}
	loaded := l.check(importPath, listed.files(listed.GoFiles), false)
	if !listed.Module.Main {
		shared.Store(key, loaded)
	}
	return loaded.found, nil
}

// Actions

// check lets Go's type checker read the files of a package, which other packages can import from then on.
//
// Parameters:
//   - `importPath`: the package's import path.
//   - `files`: the files. Without the bodies, they lose the imports that only bodies use.
//   - `bodies`: whether to read the bodies of the functions.
//
// Returns:
//   - `*loadedPackage`: the package.
func (l *loader) check(importPath string, files []*ast.File, bodies bool) *loadedPackage {

	renamed := l.listed[importPath].ImportMap
	if !bodies {
		for _, file := range files {
			l.outline(file, renamed)
		}
	}

	loaded := &loadedPackage{}
	if !l.listed[importPath].Standard {
		loaded.meanings = types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	}
	_, processor, _ := strings.Cut(l.system, "/")
	settings := types.Config{
		Error: func(err error) {
			if mistake, ok := errors.AsType[types.Error](err); ok {
				loaded.mistakes = append(loaded.mistakes, mistake)
			}
		},
		IgnoreFuncBodies: !bodies,
		Importer: importer(func(path string) (*types.Package, error) {
			return l.load(cmp.Or(renamed[path], path))
		}),
		Sizes: types.SizesFor("gc", processor),
	}
	//nolint:errcheck // diagnose-ignored-error: it's in mistakes; see docs/architecture/2.8-eventing-infrastructure.md
	loaded.found, _ = settings.Check(importPath, places, files, &loaded.meanings)
	if !l.listed[importPath].Standard {
		loaded.declared = declarations(files, loaded.meanings.Defs)
	}
	l.loaded[importPath] = loaded
	return loaded
}

// foldersBeside lists the folders of the packages that another one needs from its own module.
//
// A package that isn't there yet counts as well. Go doesn't know its module, but its import path tells.
//
// Parameters:
//   - `importPath`: the import path of the other package, which list has asked the go command about.
//
// Returns:
//   - `[]string`: the folders, sorted, as paths in the module with slashes.
func (l *loader) foldersBeside(importPath string) []string {

	var folders []string
	module := l.listed[importPath].Module.Path
	for other := range l.listed {
		folder, inside := strings.CutPrefix(other+"/", module+"/")
		if inside && other != importPath && slices.Contains([]string{"", module}, l.listed[other].Module.Path) {
			folders = append(folders, cmp.Or(strings.TrimSuffix(folder, "/"), "."))
		}
	}
	slices.Sort(folders)
	return folders
}

// hasImportsOf reports whether the loader has the same packages for all imports of a package from another loader.
//
// The versions of two modules can differ, and Go takes the types of two versions for different ones.
//
// Parameters:
//   - `found`: the package.
//
// Returns:
//   - `bool`: whether the loader can use the package.
func (l *loader) hasImportsOf(found *types.Package) bool {

	return !slices.ContainsFunc(found.Imports(), func(imported *types.Package) bool {
		own, err := l.load(imported.Path())
		return err != nil || own != imported
	})
}

// outline takes away the imports that no declaration in a file needs, because only bodies of functions use them.
//
// Parameters:
//   - `file`: the file.
//   - `renamed`: the import paths that stand for others in the file's package.
func (l *loader) outline(file *ast.File, renamed map[string]string) {

	used := map[string]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		if selector, ok := node.(*ast.SelectorExpr); ok {
			if name, ok := selector.X.(*ast.Ident); ok {
				used[name.Name] = true
			}
		}
		_, body := node.(*ast.BlockStmt)
		return !body
	})

	names, unclear := map[ast.Spec]string{}, maps.Clone(used)
	for _, spec := range file.Imports {
		if spec.Name != nil {
			names[spec] = spec.Name.Name
		} else if path, err := strconv.Unquote(spec.Path.Value); err == nil {
			names[spec] = l.listed[cmp.Or(renamed[path], path)].Name
		}
		delete(unclear, names[spec])
	}

	needless := func(spec ast.Spec) bool {
		name := names[spec]
		return name != "." && !used[name] && (name != "" || len(unclear) == 0)
	}
	file.Decls = slices.DeleteFunc(file.Decls, func(declaration ast.Decl) bool {
		group, ok := declaration.(*ast.GenDecl)
		if !ok || group.Tok != token.IMPORT {
			return false
		}
		group.Specs = slices.DeleteFunc(group.Specs, needless)
		return len(group.Specs) == 0
	})
}

// endregion

// endregion

// region SUPPORTING TYPES

// importer lets a function import packages for Go's type checker.
type importer func(importPath string) (*types.Package, error)

// region EXPORTED METHODS

// region Behaviors

// Import imports a package.
//
// Parameters:
//   - `importPath`: what the importing file writes.
//
// Returns:
//   - `*types.Package`: the package.
//   - `error`: why there is none.
func (i importer) Import(importPath string) (*types.Package, error) {

	return i(importPath)
}

// endregion

// endregion

// listedPackage is what the go command says about a package.
type listedPackage struct {
	Dir        string               // its folder
	Error      struct{ Err string } // why it can't be compiled
	GoFiles    []string             // the names of the files that Go compiles
	ImportMap  map[string]string    // the import paths in the files that stand for others
	ImportPath string               // its import path
	Match      []string             // the arguments of the go command that name it
	Module     listedModule         // the module that it belongs to
	Name       string               // its name
	Standard   bool                 // whether it belongs to Go's own library

	IgnoredGoFiles []string // the names of the files that Go leaves out on this system, tests among them
}

// region UNEXPORTED METHODS

// region Behaviors

// file reads one file of the package.
//
// Parameters:
//   - `name`: the name of the file.
//
// Returns:
//   - `*ast.File`: the file, with a gap at each syntax error, or nil when it can't be read.
func (p *listedPackage) file(name string) *ast.File {

	//nolint:errcheck // diagnose-ignored-error: Go reports it; see docs/architecture/2.8-eventing-infrastructure.md
	file, _ := parser.ParseFile(places, filepath.Join(p.Dir, name), nil, parser.SkipObjectResolution)
	return file
}

// files reads several files of the package, all at the same time.
//
// Parameters:
//   - `names`: the names of the files.
//
// Returns:
//   - `[]*ast.File`: the files that it can read.
func (p *listedPackage) files(names []string) []*ast.File {

	files := make([]*ast.File, len(names))
	var group sync.WaitGroup
	for i, name := range names {
		group.Go(func() { files[i] = p.file(name) })
	}
	group.Wait()
	return slices.DeleteFunc(files, func(file *ast.File) bool { return file == nil })
}

// endregion

// endregion

// listedModule is what the go command says about a module.
type listedModule struct {
	Main bool   // whether it is the one that the go command works in
	Path string // the beginning of its packages' import paths
}

// loadedPackage is a package that Go's type checker has read.
type loadedPackage struct {
	found    *types.Package            // what it declares, as far as Go understands it
	meanings types.Info                // what the names in it stand for, unless it belongs to Go's own library
	declared map[types.Object]ast.Node // the syntax that declares each of its names, again without Go's own library
	mistakes []types.Error             // the mistakes in it, each with its place
}

// endregion

// region HELPER FUNCTIONS

// declarations finds the syntax that declares each name in files, except for those in functions.
//
// Parameters:
//   - `files`: the files.
//   - `meanings`: what Go's type checker makes of the names that the files declare.
//
// Returns:
//   - `map[types.Object]ast.Node`: the syntax of each function, method, type, variable and constant.
func declarations(files []*ast.File, meanings map[*ast.Ident]types.Object) map[types.Object]ast.Node {

	declared := map[types.Object]ast.Node{}
	for _, file := range files {
		for _, declaration := range file.Decls {
			switch t := declaration.(type) {
			case *ast.FuncDecl:
				declared[meanings[t.Name]] = t
			case *ast.GenDecl:
				for name, syntax := range namesIn(t) {
					declared[meanings[name]] = syntax
				}
			}
		}
	}
	return declared
}

// namesIn finds the names that a declaration of types, variables or constants declares.
//
// A constant without a value repeats the one before it, so each constant stands for its whole group.
//
// Parameters:
//   - `group`: the declaration, which can have several specs.
//
// Returns:
//   - `map[*ast.Ident]ast.Node`: the syntax for each name.
func namesIn(group *ast.GenDecl) map[*ast.Ident]ast.Node {

	names := map[*ast.Ident]ast.Node{}
	for _, spec := range group.Specs {
		switch t := spec.(type) {
		case *ast.TypeSpec:
			names[t.Name] = t
		case *ast.ValueSpec:
			for _, name := range t.Names {
				names[name] = t
				if group.Tok == token.CONST {
					names[name] = group
				}
			}
		}
	}
	return names
}

// endregion
