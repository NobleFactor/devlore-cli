// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Command devlore-inventory links the packages that announce themselves to the engine into a program.
//
// It scans Go code for calls to op.AnnounceProvider and op.AnnounceResource, by any name that a file gives to pkg/op,
// and writes a file of blank imports, one for each package with such a call. A program that uses pkg/op imports the
// package of that file.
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
	"errors"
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

// announcers are the functions of pkg/op that a package calls in its init to announce itself.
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

// endregion

// region HELPER FUNCTIONS

// announces reports whether the package in a folder announces itself.
//
// Parameters:
//   - `folder`: the package's folder.
//   - `output`: the inventory's file, which it doesn't read.
//   - `framework`: the import path of pkg/op.
//
// Returns:
//   - `bool`: true when a file that Go compiles for it does. A program doesn't count, because nothing can import it.
//   - `error`: a file that can't be read, a syntax error, or files of two packages.
func announces(folder, output, framework string) (bool, error) {

	builds, err := gosource.Builds(folder, func(name string) bool { return filepath.Join(folder, name) == output })
	if err != nil {
		return false, err
	}

	for _, build := range builds {
		if build.Name == "main" {
			continue
		}
		for _, name := range build.Files {
			found, err := usesAnnouncer(name, framework)
			if err != nil {
				return false, err
			}
			if !found {
				continue
			}
			leftOver, err := isLeftOver(name)
			if err != nil || !leftOver {
				return err == nil, err
			}
		}
	}
	return false, nil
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
	for _, root := range roots {
		folders, err := packageFolders(root)
		if err != nil {
			return nil, err
		}
		for _, folder := range folders {
			found, err := announces(folder, filepath.Clean(output), framework)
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

// isLeftOver reports whether a file is what star generated for a provider that is gone.
//
// star deletes such a file. But that takes a star, and none can be built that still imports the file's package.
//
// Parameters:
//   - `name`: a file that announces a package.
//
// Returns:
//   - `bool`: true for star's code in a folder called gen, when only star's code is left of the package above it.
//   - `error`: a file that can't be read, or a package that is broken.
func isLeftOver(name string) (bool, error) {

	mark, err := gosource.Mark(name)
	if err != nil || mark != gosource.StarMark || filepath.Base(filepath.Dir(name)) != "gen" {
		return false, err
	}

	var markErr error
	provider := filepath.Dir(filepath.Dir(name))
	builds, err := gosource.Builds(provider, func(name string) bool {
		mark, err := gosource.Mark(filepath.Join(provider, name))
		if err != nil {
			markErr = err
		}
		return mark == gosource.StarMark
	})
	if err != nil || markErr != nil {
		return false, errors.Join(markErr, err)
	}
	return !slices.ContainsFunc(builds, func(build gosource.Build) bool { return len(build.Files) > 0 }), nil
}

// packageFolders lists a folder and all that is below it.
//
// As Go does, it leaves out testdata, and each name that begins with a dot or an underscore.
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
		if name != root && (entry.Name() == "testdata" || strings.ContainsRune("._", rune(entry.Name()[0]))) {
			return filepath.SkipDir
		}
		folders = append(folders, name)
		return nil
	})
	return folders, err
}

// usesAnnouncer reports whether a file uses one of the functions that announce a package.
//
// Go's type checker says what each name in the file means. A file can call pkg/op what it likes, and it can call
// something else AnnounceProvider.
//
// Parameters:
//   - `name`: the file.
//   - `framework`: the import path of pkg/op.
//
// Returns:
//   - `bool`: true when it does.
//   - `error`: a file that can't be read, or a syntax error, with its place.
func usesAnnouncer(name, framework string) (bool, error) {

	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, name, nil, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}

	op := types.NewPackage(framework, path.Base(framework))
	for _, announcer := range announcers {
		signature := types.NewSignatureType(nil, nil, nil, nil, nil, false)
		op.Scope().Insert(types.NewFunc(token.NoPos, op, announcer, signature))
	}
	op.MarkComplete()

	meanings := types.Info{Uses: map[*ast.Ident]types.Object{}}
	config := types.Config{Error: func(error) {}, Importer: frameworkAlone{op}}
	//nolint:errcheck // diagnose-ignored-error: lacks other code; see docs/architecture/2.8-eventing-infrastructure.md
	_, _ = config.Check(file.Name.Name, fileSet, []*ast.File{file}, &meanings)
	for _, meaning := range meanings.Uses {
		if meaning.Pkg() == op {
			return true, nil
		}
	}
	return false, nil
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
