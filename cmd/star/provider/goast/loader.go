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
	loaded map[string]*types.Package // the packages, by import path, with nil for one that isn't complete yet
}

// region UNEXPORTED METHODS

// region Behaviors

// Fallible actions

// list asks the go command about a package, about those that its files import, and about all that these need.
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
		"-e", "-deps", "-json=Dir,Error,GoFiles,ImportMap,ImportPath,Match,Module,Name", "--", ".",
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
	l.listed, l.loaded = map[string]listedPackage{}, map[string]*types.Package{}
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
		return found, nil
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
		if found, ok := known.(*types.Package); ok && l.hasImportsOf(found) {
			l.loaded[importPath] = found
			return found, nil
		}
	}
	// diagnose-ignored-error: Go's compiler reports the mistakes; see docs/architecture/2.8-eventing-infrastructure.md
	found, _ := l.check(importPath, parseFiles(listed.Dir, listed.GoFiles), false, nil)
	if !listed.Module.Main {
		shared.Store(key, found)
	}
	return found, nil
}

// Actions

// check lets Go's type checker read the files of a package, which other packages can import from then on.
//
// Parameters:
//   - `importPath`: the package's import path.
//   - `files`: the files. Without the bodies, they lose the imports that only bodies use.
//   - `bodies`: whether to read the bodies of the functions.
//   - `info`: takes what the names in the files stand for, or nil.
//
// Returns:
//   - `*types.Package`: the package, as far as Go understands it.
//   - `[]types.Error`: the mistakes in the files, each with its place.
func (l *loader) check(
	importPath string, files []*ast.File, bodies bool, info *types.Info,
) (*types.Package, []types.Error) {

	renamed := l.listed[importPath].ImportMap
	if !bodies {
		for _, file := range files {
			l.outline(file, renamed)
		}
	}

	var mistakes []types.Error
	_, processor, _ := strings.Cut(l.system, "/")
	settings := types.Config{
		Error: func(err error) {
			if mistake, ok := errors.AsType[types.Error](err); ok {
				mistakes = append(mistakes, mistake)
			}
		},
		IgnoreFuncBodies: !bodies,
		Importer: importer(func(path string) (*types.Package, error) {
			return l.load(cmp.Or(renamed[path], path))
		}),
		Sizes: types.SizesFor("gc", processor),
	}
	//nolint:errcheck // diagnose-ignored-error: it's in mistakes; see docs/architecture/2.8-eventing-infrastructure.md
	found, _ := settings.Check(importPath, places, files, info)
	l.loaded[importPath] = found
	return found, mistakes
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
	Module     struct{ Main bool }  // whether it belongs to the module that the go command works in
	Name       string               // its name
}

// endregion

// region HELPER FUNCTIONS

// parseFile reads a file of an imported package.
//
// Parameters:
//   - `path`: the file.
//
// Returns:
//   - `*ast.File`: the file, with a gap at each syntax error, or nil when it can't be read.
func parseFile(path string) *ast.File {

	//nolint:errcheck // diagnose-ignored-error: Go reports it; see docs/architecture/2.8-eventing-infrastructure.md
	file, _ := parser.ParseFile(places, path, nil, parser.SkipObjectResolution)
	return file
}

// parseFiles reads files of an imported package, all at the same time.
//
// Parameters:
//   - `folder`: the package's folder.
//   - `names`: the names of the files.
//
// Returns:
//   - `[]*ast.File`: the files that it can read.
func parseFiles(folder string, names []string) []*ast.File {

	files := make([]*ast.File, len(names))
	var group sync.WaitGroup
	for i, name := range names {
		group.Go(func() { files[i] = parseFile(filepath.Join(folder, name)) })
	}
	group.Wait()
	return slices.DeleteFunc(files, func(file *ast.File) bool { return file == nil })
}

// endregion
