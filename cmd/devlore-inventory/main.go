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
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// announceSelectors are the functions of pkg/op that a package calls in its init to announce itself.
var announceSelectors = map[string]bool{
	"AnnounceProvider": true,
	"AnnounceResource": true,
}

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

// region HELPER FUNCTIONS

// announces reports whether a file uses one of the functions that announce a package.
//
// A file can import pkg/op by another name, or with a dot, which puts the functions into the file's own scope.
//
// Parameters:
//   - `file`: the parsed file.
//   - `framework`: the import path of pkg/op.
//
// Returns:
//   - `bool`: true when it does.
func announces(file *ast.File, framework string) bool {

	names := map[string]bool{}
	for _, spec := range file.Imports {
		imported, err := strconv.Unquote(spec.Path.Value)
		if err != nil || imported != framework {
			continue
		}
		name := path.Base(framework)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		names[name] = true
	}

	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.Ident:
			found = found || names["."] && announceSelectors[node.Name]
		case *ast.SelectorExpr:
			qualifier, ok := node.X.(*ast.Ident)
			found = found || ok && names[qualifier.Name] && announceSelectors[node.Sel.Name]
		}
		return !found
	})
	return found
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

	var folders []string
	for _, root := range roots {
		names, err := goFiles(root)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if name == filepath.Clean(output) {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
			if err != nil {
				return nil, err
			}
			if announces(file, framework) && !isLeftOver(name) {
				folders = append(folders, filepath.Dir(name))
			}
		}
	}

	slices.Sort(folders)
	return slices.Compact(folders), nil
}

// goFiles lists the files from which Go builds the packages in a folder and in all folders below it.
//
// As Go does, it leaves out tests, testdata, and each name that begins with a dot or an underscore.
//
// Parameters:
//   - `root`: the folder.
//
// Returns:
//   - `[]string`: the files' paths, which begin with the folder's.
//   - `error`: a folder that can't be read.
func goFiles(root string) ([]string, error) {

	var names []string
	//nolint:gosec // G703: repo path from the local tool's argv.
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		ignored := name != root && (entry.Name() == "testdata" || strings.ContainsRune("._", rune(entry.Name()[0])))
		if ignored && entry.IsDir() {
			return filepath.SkipDir
		}
		if !ignored && !entry.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			names = append(names, name)
		}
		return nil
	})
	return names, err
}

// isLeftOver reports whether a file is what star generated for a provider that is gone.
//
// star deletes such a file. But that takes a star, and none can be built that still imports the file's package.
//
// Parameters:
//   - `name`: a file that announces a package.
//
// Returns:
//   - `bool`: true for generated code in a folder called gen, when nobody wrote Go code in the folder above it.
func isLeftOver(name string) bool {

	folder := filepath.Dir(name)
	if filepath.Base(folder) != "gen" || !strings.HasSuffix(name, ".gen.go") {
		return false
	}
	sources, err := filepath.Glob(filepath.Join(filepath.Dir(folder), "*.go"))
	return err == nil && !slices.ContainsFunc(sources, func(source string) bool {
		return !strings.HasSuffix(source, ".gen.go") && !strings.HasSuffix(source, "_test.go")
	})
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
