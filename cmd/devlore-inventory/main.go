// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Command devlore-inventory links the packages that announce themselves to the engine into a program.
//
// A package announces itself by a call to op.AnnounceProvider or op.AnnounceResource that Go makes when a program
// starts. The command finds these calls in Go code, by any name that a file gives to pkg/op, and writes a file of blank
// imports, one for each such package. A program that uses pkg/op imports the package of that file.
//
// Usage:
//
//	devlore-inventory <output> <module> <search-root>...
//
// Example:
//
//	devlore-inventory pkg/op/inventory/inventory.gen.go github.com/NobleFactor/devlore-cli pkg/op
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/NobleFactor/devlore-cli/cmd/star/provider/goast/gosource"
)

// announcers are the functions of pkg/op that a package calls to announce itself.
var announcers = []string{"AnnounceProvider", "AnnounceResource"}

// main writes the inventory that its arguments ask for.
func main() {

	if len(os.Args) < 4 {
		fmt.Fprintf(os.Stderr, "usage: devlore-inventory <output> <module> <search-root>...\n")
		os.Exit(64) // EX_USAGE
	}

	output := os.Args[1]
	module := os.Args[2]
	roots := os.Args[3:]

	packages, err := findAnnouncingPackages(roots, output, module+"/pkg/op")
	if err != nil {
		//nolint:gosec // G705: terminal text output; no HTML sink.
		fmt.Fprintf(os.Stderr, "scan for op.Announce*() call sites: %v\n", err)
		os.Exit(65) // EX_DATAERR
	}
	if len(packages) == 0 {
		fmt.Fprintf(os.Stderr, "no op.Announce*() call sites found\n")
		os.Exit(66) // EX_NOINPUT
	}

	// An import path always has slashes. A folder's path has the system's separators, which are backslashes on Windows.
	imports := make([]string, len(packages))
	for i, dir := range packages {
		imports[i] = module + "/" + filepath.ToSlash(dir)
	}

	// The package has the name of the output's folder, but a folder right below cmd holds package main.
	dir := filepath.Dir(output)
	packageName := filepath.Base(dir)
	if filepath.Base(filepath.Dir(dir)) == "cmd" {
		packageName = "main"
	}

	if err := writeInventory(output, packageName, imports); err != nil {
		//nolint:gosec // G705: markdown text output; no HTML sink.
		fmt.Fprintf(os.Stderr, "write %s: %v\n", output, err)
		os.Exit(73) // EX_CANTCREAT
	}

	//nolint:gosec // G705: terminal text output; no HTML sink.
	fmt.Fprintf(os.Stderr, "wrote %s (%d packages)\n", output, len(imports))
}

// region SUPPORTING TYPES

// frameworkAlone gives Go's type checker pkg/op for the imports of a file, and no other package.
type frameworkAlone struct {
	framework *types.Package // pkg/op, with the functions that announce and nothing else
}

// region EXPORTED METHODS

// region Behaviors

// Import returns pkg/op.
//
// Parameters:
//   - `importPath`: the import path that a file names.
//
// Returns:
//   - `*types.Package`: the package.
//   - `error`: for every other import path. The type checker goes on without knowing what that package declares.
func (f frameworkAlone) Import(importPath string) (*types.Package, error) {

	if importPath != f.framework.Path() {
		return nil, fmt.Errorf("the inventory doesn't read %s", importPath)
	}
	return f.framework, nil
}

// endregion

// endregion

// startUp follows what a package does when a program starts. That is all that a blank import of it can lead to.
//
// It goes by the names in the package's code. So it finds calls that never happen, such as one behind a condition that
// never holds, but it misses none that the package makes.
type startUp struct {
	found     bool                      // whether the code that runs names a function of the framework
	framework *types.Package            // pkg/op, with the functions that announce and nothing else
	meanings  types.Info                // what each name stands for, and which expressions are types
	open      []ast.Node                // the code that runs, or can run, and that nobody has read so far
	unused    map[types.Object]ast.Node // what the code declares, as long as nothing that runs names it
}

// region UNEXPORTED METHODS

// region Behaviors

// assign takes in what a declaration or an assignment gives to its names.
//
// A value that Go finds without a call does nothing by itself. It counts once the code uses its name, and the name _
// has no use.
//
// Parameters:
//   - `names`: the names, or whatever else stands on the left.
//   - `kind`: the type that a declaration names, or nil.
//   - `values`: one value for each name, one for all of them, or none.
func (s *startUp) assign(names []ast.Expr, kind ast.Expr, values []ast.Expr) {

	for i, name := range names {
		given := &ast.CompositeLit{Type: kind}
		if len(values) == len(names) {
			given.Elts = values[i : i+1]
		} else if i == 0 {
			given.Elts = values
		}

		switch ident, isName := name.(*ast.Ident); {
		case !isName:
			s.open = append(s.open, name, given)
		case ident.Name != "_" && s.meanings.Defs[ident] == nil, slices.ContainsFunc(given.Elts, s.calls):
			s.open = append(s.open, given)
		case ident.Name != "_":
			s.unused[s.meanings.Defs[ident]] = given
		}
	}
}

// calls reports whether Go calls a function to find a value.
//
// Parameters:
//   - `value`: the value.
//
// Returns:
//   - `bool`: false when it only names functions, converts them to a type, or holds one that has a call in its body.
func (s *startUp) calls(value ast.Expr) bool {

	found := false
	ast.Inspect(value, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			called := s.meanings.Types[call.Fun]
			found = found || !called.IsType() && !called.IsBuiltin()
		}
		_, isBody := node.(*ast.FuncLit)
		return !found && !isBody
	})
	return found
}

// reaches reports whether the package's code names a function of the framework when a program starts.
//
// Go starts with the values of the package's variables, and then runs its init functions.
//
// Parameters:
//   - `files`: the package's files.
//
// Returns:
//   - `bool`: whether it does.
func (s *startUp) reaches(files []*ast.File) bool {

	for _, file := range files {
		for _, declaration := range file.Decls {
			function, isFunction := declaration.(*ast.FuncDecl)
			switch {
			case !isFunction:
				ast.Inspect(declaration, s.visit)
			case function.Recv == nil && function.Name.Name == "init":
				s.open = append(s.open, function)
			default:
				s.unused[s.meanings.Defs[function.Name]] = function
			}
		}
	}

	for len(s.open) > 0 && !s.found {
		node := s.open[len(s.open)-1]
		s.open = s.open[:len(s.open)-1]
		ast.Inspect(node, s.visit)
	}
	return s.found
}

// use takes in that the code names something. What it names can run then, and so can each method of a type.
//
// Parameters:
//   - `meaning`: what the name stands for, or nil when the type checker doesn't know.
func (s *startUp) use(meaning types.Object) {

	used := []types.Object{meaning}
	switch t := meaning.(type) {
	case nil:
		return
	case *types.Func:
		used[0] = t.Origin()
	case *types.TypeName:
		if named, ok := types.Unalias(t.Type()).(*types.Named); ok {
			for method := range named.Origin().Methods() {
				used = append(used, method)
			}
		}
	}

	s.found = s.found || meaning.Pkg() == s.framework
	for _, object := range used {
		if node, ok := s.unused[object]; ok {
			delete(s.unused, object)
			s.open = append(s.open, node)
		}
	}
}

// visit reads one part of the code. It keeps a declaration for later, until something that runs names what it declares.
//
// Parameters:
//   - `node`: the part, or nil after the last one inside another.
//
// Returns:
//   - `bool`: whether to go on with what is inside the part.
func (s *startUp) visit(node ast.Node) bool {

	switch t := node.(type) {
	case *ast.AssignStmt:
		s.assign(t.Lhs, nil, t.Rhs)
	case *ast.TypeSpec:
		s.unused[s.meanings.Defs[t.Name]] = t.Type
	case *ast.ValueSpec:
		names := make([]ast.Expr, len(t.Names))
		for i, name := range t.Names {
			names[i] = name
		}
		s.assign(names, t.Type, t.Values)
	case *ast.Ident:
		s.use(s.meanings.Uses[t])
	default:
		return true
	}
	return false
}

// endregion

// endregion

// endregion

// region HELPER FUNCTIONS

// announces reports whether the package in a folder announces itself.
//
// Parameters:
//   - `folder`: the package's folder.
//   - `output`: the inventory's file, which it doesn't read.
//   - `framework`: the import path of pkg/op.
//   - `reader`: finds the files that Go compiles.
//
// Returns:
//   - `bool`: true when the package does on some system. A program doesn't count, because nothing can import it.
//   - `error`: a file that can't be read, a syntax error in any file that Go compiles, or files of two packages.
func announces(folder, output, framework string, reader *gosource.Reader) (bool, error) {

	lost, err := lostFiles(folder, reader)
	if err != nil {
		return false, err
	}
	builds, err := reader.Builds(folder, func(name string) bool {
		return filepath.Join(folder, name) == output || slices.Contains(lost, name)
	})
	if err != nil {
		return false, err
	}

	fileSet, files := token.NewFileSet(), map[string]*ast.File{}
	for _, build := range builds {
		for _, name := range build.Files {
			if files[name] != nil {
				continue
			}
			if files[name], err = parser.ParseFile(fileSet, name, nil, parser.SkipObjectResolution); err != nil {
				return false, err
			}
		}
	}

	return slices.ContainsFunc(builds, func(build gosource.Build) bool {
		var parsed []*ast.File
		for _, name := range build.Files {
			parsed = append(parsed, files[name])
		}
		return build.Name != "main" && registers(parsed, fileSet, framework)
	}), nil
}

// findAnnouncingPackages lists the folders whose Go code announces a package.
//
// It doesn't read the inventory that it's for. That has blank imports alone, and a merge can leave a conflict in it.
//
// Parameters:
//   - `roots`: the folders to search, with all that is below them.
//   - `output`: the inventory's file.
//   - `framework`: the import path of pkg/op, which declares the functions that announce.
//
// Returns:
//   - `[]string`: each folder once, sorted.
//   - `error`: a folder or a file that can't be read, or a syntax error, with its place.
func findAnnouncingPackages(roots []string, output, framework string) ([]string, error) {

	var announcing []string
	var reader gosource.Reader
	for _, root := range roots {
		folders, err := packageFolders(root)
		if err != nil {
			return nil, err
		}
		for _, folder := range folders {
			found, err := announces(folder, filepath.Clean(output), framework, &reader)
			if err != nil {
				return nil, err
			}
			if found {
				announcing = append(announcing, folder)
			}
		}
	}

	slices.Sort(announcing)
	return slices.Compact(announcing), nil
}

// lostFiles lists the files that star generated for a provider that is gone.
//
// star deletes such files. But that takes a star, and none can be built that still imports their package.
//
// Parameters:
//   - `folder`: the folder to look in.
//   - `reader`: finds the files that Go compiles.
//
// Returns:
//   - `[]string`: the files' names. There are some only in a folder called gen, when star generated all the code that
//     is left of the package above it.
//   - `error`: a file that can't be read, or a package that is broken.
func lostFiles(folder string, reader *gosource.Reader) ([]string, error) {

	if filepath.Base(folder) != "gen" {
		return nil, nil
	}
	provider := filepath.Dir(folder)
	generated, err := starFiles(provider)
	if err != nil {
		return nil, err
	}
	builds, err := reader.Builds(provider, func(name string) bool { return slices.Contains(generated, name) })
	if err != nil || slices.ContainsFunc(builds, func(build gosource.Build) bool { return len(build.Files) > 0 }) {
		return nil, err
	}
	return starFiles(folder)
}

// packageFolders lists a folder and all that is below it.
//
// Like Go's pattern ./..., it leaves out other modules, the folders testdata and vendor, and each name that begins with
// a dot or an underscore.
//
// Parameters:
//   - `root`: the folder.
//
// Returns:
//   - `[]string`: the folders' paths, which begin with the root's.
//   - `error`: a folder that can't be read.
func packageFolders(root string) ([]string, error) {

	var folders []string
	//nolint:gosec // G703: repo path from the local tool's argv.
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return err
		}
		if name != root {
			module, err := os.Stat(filepath.Join(name, "go.mod"))
			if err == nil && !module.IsDir() || strings.ContainsRune("._", rune(entry.Name()[0])) ||
				slices.Contains([]string{"testdata", "vendor"}, entry.Name()) {
				return filepath.SkipDir
			}
		}
		folders = append(folders, name)
		return nil
	})
	return folders, err
}

// registers reports whether a package names a function that announces it, in code that runs when a program starts.
//
// Go's type checker says what each name in the files means. A file can call pkg/op what it likes, and it can call
// something else AnnounceProvider. A call that another package makes for this one isn't found.
//
// Parameters:
//   - `files`: the files that Go compiles for the package.
//   - `fileSet`: knows them.
//   - `framework`: the import path of pkg/op.
//
// Returns:
//   - `bool`: true when it does.
func registers(files []*ast.File, fileSet *token.FileSet, framework string) bool {

	op := types.NewPackage(framework, path.Base(framework))
	for _, announcer := range announcers {
		signature := types.NewSignatureType(nil, nil, nil, nil, nil, false)
		op.Scope().Insert(types.NewFunc(token.NoPos, op, announcer, signature))
	}
	op.MarkComplete()

	meanings := types.Info{
		Defs: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{},
		Uses: map[*ast.Ident]types.Object{},
	}
	config := types.Config{Error: func(error) {}, Importer: frameworkAlone{op}}
	//nolint:errcheck // diagnose-ignored-error: lacks other code; see docs/architecture/2.8-eventing-infrastructure.md
	_, _ = config.Check("inventory", fileSet, files, &meanings)

	start := startUp{framework: op, meanings: meanings, unused: map[types.Object]ast.Node{}}
	return start.reaches(files)
}

// starFiles lists the Go files in a folder that star generated.
//
// Parameters:
//   - `folder`: the folder.
//
// Returns:
//   - `[]string`: the files' names.
//   - `error`: a folder or a file that can't be read.
func starFiles(folder string) ([]string, error) {

	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}

	var names []string
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".go" {
			continue
		}
		mark, err := gosource.Mark(filepath.Join(folder, entry.Name()))
		if err != nil {
			return nil, err
		}
		if mark == gosource.StarMark {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

// writeInventory writes the file of blank imports, with the header that `star lint copyright` asks for.
//
// Parameters:
//   - `output`: the file to write.
//   - `packageName`: the name of its package.
//   - `imports`: the import paths, sorted.
//
// Returns:
//   - `error`: why the file couldn't be written.
func writeInventory(output, packageName string, imports []string) error {

	var b strings.Builder

	b.WriteString("// SPDX-License-Identifier: Apache-2.0\n")
	b.WriteString("// Copyright Noble Factor. All rights reserved.\n")
	b.WriteString("\n")
	b.WriteString("// Code generated by devlore-inventory; DO NOT EDIT.\n")
	b.WriteString("\n")
	//nolint:gosec // G705: markdown text output; no HTML sink.
	fmt.Fprintf(&b, "package %s\n", packageName)
	b.WriteString("\n")
	b.WriteString("import (\n")
	for _, imp := range imports {
		//nolint:gosec // G705: markdown text output; no HTML sink.
		fmt.Fprintf(&b, "\t_ %q\n", imp)
	}
	b.WriteString(")\n")

	//nolint:gosec // G306: the generated inventory document is shared content (0o644).
	return os.WriteFile(output, []byte(b.String()), 0o644)
}

// endregion
