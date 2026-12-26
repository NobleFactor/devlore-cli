// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// This walk is in a test file, unlike the checks in invariants.go, so that no program links Go's type checker.

// stdoutQuestions are the methods of `os.Stdout` that ask about it and write nothing.
var stdoutQuestions = []string{"Fd", "Name", "Stat"}

// NoDirectStdout reads every non-test Go file under the directories, whatever platform it is for, and reports every mention
// of a way around the sink: `os.Stdout`, `fmt.Print*`, and `OutOrStdout`, which is the command's stdout under another name
// and is how a hand-shaped write escaped this walk (#794). It reports a call of the `print` and `println` builtins too,
// which go around the narrator as well. A mention is enough, because whatever gets the stream or the function can write
// with it: `io.WriteString`, an encoder, a child process, a variable.
//
// Two mentions of `os.Stdout` write nothing and are not reported: a question to it, one of [stdoutQuestions], and a
// comparison with it, whether or not the comparison converts it to another type first.
//
// The walk goes by what a name stands for where it is (see [goPackage.standsFor]), so a file can import `fmt` and `os`
// under names of its own, and give a variable the name of a package. A dot import leaves no name to go by, and the linter
// refuses those.
//
// Two functions are exempt and only two, both in [sharedPackage]: [RunInteractive], the seam every interactive child goes
// through, and [Emit], which calls `OutOrStdout` to build the pipeline every result renders through
// (10-command-line-interface.md §5, §10). A method of either name is reported like any other code, and so is a function of
// either name anywhere else.
//
// Parameters:
//   - `root`: the repository's root.
//   - `dirs`: package directories to walk, recursively, as paths from the root; `testdata` directories are skipped.
//
// Returns:
//   - `[]string`: one line per mention, as `file:line:column: what`, in the order of the walk.
//   - `error`: a file that cannot be read or parsed.
func NoDirectStdout(root string, dirs ...string) ([]string, error) {

	paths := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		paths = append(paths, filepath.Join(root, filepath.FromSlash(dir)))
	}

	// A folder can hold a second package, such as a program that generates a file of the first.
	type source struct{ folder, name string }
	type walkedFile struct {
		*goPackage
		syntax *ast.File
	}
	var walked []walkedFile
	read := map[source]*goPackage{}
	err := walkGoFiles(paths, func(filename string, file *ast.File, fset *token.FileSet) {
		from := source{filepath.Dir(filename), file.Name.Name}
		if read[from] == nil {
			read[from] = &goPackage{folder: from.folder, fset: fset}
		}
		read[from].files = append(read[from].files, file)
		walked = append(walked, walkedFile{read[from], file})
	})
	if err != nil {
		return nil, err
	}

	var violations []string
	for _, file := range walked {
		skip := map[ast.Node]bool{}
		if file.folder == filepath.Join(root, filepath.FromSlash(sharedPackage)) {
			skip = exemptBodies(file.syntax)
		}
		ast.Inspect(file.syntax, func(node ast.Node) bool {
			if skip[node] {
				return false
			}
			for _, operand := range comparedOperands(node) {
				if stream := file.stdoutIn(operand); stream != nil {
					skip[stream] = true
				}
			}
			what, settled := file.aroundTheSink(node)
			if what != "" {
				violations = append(violations, fmt.Sprintf("%s: %s", file.fset.Position(node.Pos()), what))
			}
			return !settled
		})
	}

	return violations, nil
}

// exemptBodies returns the function bodies of [sharedPackage] that [NoDirectStdout] does not look inside.
//
// Two seams, and only these two: [RunInteractive] hands a child process the terminal, and [Emit] is the one
// caller of `OutOrStdout`, because every result reaches stdout through the pipeline it builds
// (10-command-line-interface.md §5, §10). A method only shares its name with them.
//
// Parameters:
//   - `file`: a parsed file of the shared package.
//
// Returns:
//   - `map[ast.Node]bool`: the bodies to skip; empty when the file has neither function.
func exemptBodies(file *ast.File) map[ast.Node]bool {

	exempt := map[ast.Node]bool{}

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil {
			continue
		}
		if fn.Name.Name == "RunInteractive" || fn.Name.Name == "Emit" {
			exempt[fn.Body] = true
		}
	}

	return exempt
}

// comparedOperands returns the expressions that a node only compares: both sides of `==` and `!=`, and what a switch
// chooses by. Comparing a stream writes nothing to it, but a call inside an operand still can.
//
// Parameters:
//   - `node`: any node.
//
// Returns:
//   - `[]ast.Expr`: the expressions; empty when the node compares nothing.
func comparedOperands(node ast.Node) []ast.Expr {

	switch n := node.(type) {
	case *ast.BinaryExpr:
		if n.Op == token.EQL || n.Op == token.NEQ {
			return []ast.Expr{n.X, n.Y}
		}
	case *ast.SwitchStmt:
		return []ast.Expr{n.Tag}
	case *ast.CaseClause:
		return n.List
	}

	return nil
}

// goPackage is one package that [NoDirectStdout] reads, with the files for every platform. Go's type checker says what the
// names in it stand for.
type goPackage struct {
	folder string
	fset   *token.FileSet
	files  []*ast.File

	// scope is the package's, with the scope of each file, function and block below it; nil until standsFor needs it.
	scope *types.Scope
	// expressions are the types of the package's expressions; nil until isType needs them.
	expressions map[ast.Expr]types.TypeAndValue
}

// aroundTheSink classifies one node: the way around the sink that it is, and whether that settles everything inside it.
//
// Parameters:
//   - `node`: any node of the package.
//
// Returns:
//   - `what`: the way, or "" when the node is none.
//   - `settled`: whether the walk has nothing left to find inside the node.
func (p *goPackage) aroundTheSink(node ast.Node) (what string, settled bool) {

	switch n := node.(type) {
	case *ast.CallExpr:
		if name, ok := ast.Unparen(n.Fun).(*ast.Ident); ok && (name.Name == "print" || name.Name == "println") {
			if _, builtin := p.standsFor(name).(*types.Builtin); builtin {
				return name.Name + "() goes around the sink and the narrator", false
			}
		}
	case *ast.SelectorExpr:
		switch {
		case n.Sel.Name == "OutOrStdout":
			return "OutOrStdout() is stdout under another name; a result reaches it through cli.Emit", false
		case strings.HasPrefix(n.Sel.Name, "Print") && p.isImport(n.X, "fmt"):
			return "fmt." + n.Sel.Name + " writes to stdout", true
		case p.stdoutIn(n) != nil:
			return "os.Stdout is written to or handed to something else; only RunInteractive may do that", true
		case p.stdoutIn(n.X) != nil && slices.Contains(stdoutQuestions, n.Sel.Name):
			return "", true
		case p.stdoutIn(n.X) != nil:
			return "os.Stdout." + n.Sel.Name + " writes to stdout", true
		}
	}

	return "", false
}

// stdoutIn returns the mention of `os.Stdout` that an expression is. Parentheses around the stream make no difference, and
// neither does a conversion of it to another type. A function that gets the stream can write to it, so its call is none.
//
// Parameters:
//   - `expr`: an expression of the package.
//
// Returns:
//   - `ast.Node`: the mention inside the expression, or nil when the expression is something else.
func (p *goPackage) stdoutIn(expr ast.Expr) ast.Node {

	switch e := ast.Unparen(expr).(type) {
	case *ast.SelectorExpr:
		if e.Sel.Name == "Stdout" && p.isImport(e.X, "os") {
			return e
		}
	case *ast.CallExpr:
		if len(e.Args) != 1 {
			return nil
		}
		// isType is slow and hardly ever needed, so the question about the stream comes first.
		if stream := p.stdoutIn(e.Args[0]); stream != nil && p.isType(e.Fun) {
			return stream
		}
	}

	return nil
}

// isImport reports whether an expression names a package that its file imports.
//
// Parameters:
//   - `expr`: an expression of the package.
//   - `path`: the imported package's path.
//
// Returns:
//   - `bool`: whether the expression names that package, under whatever name the file gives it.
func (p *goPackage) isImport(expr ast.Expr, path string) bool {

	name, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	imported, ok := p.standsFor(name).(*types.PkgName)

	return ok && imported.Imported().Path() == path
}

// standsFor returns what a name stands for where it is: a parameter or a variable before a package that the file imports
// under the same name.
//
// The type checker finds errors too, and they make no difference here, because it goes on to the end and records every
// declaration. There are always some: the files can be for platforms that exclude each other, and the imported packages
// are empty (see [importedPackages]).
//
// Parameters:
//   - `name`: a name in the package.
//
// Returns:
//   - `types.Object`: what the name stands for, or nil when nothing around it declares the name.
func (p *goPackage) standsFor(name *ast.Ident) types.Object {

	if p.scope == nil {
		config := types.Config{Importer: importedPackages{}, Error: func(error) {}}
		checked, _ := config.Check(p.folder, p.fset, p.files, nil)
		p.scope = checked.Scope()
	}
	_, object := p.scope.Innermost(name.Pos()).LookupParent(name.Name, name.Pos())

	return object
}

// isType reports whether an expression names a type. To call a type is to convert a value to it, which writes nothing.
//
// Whether `io.Writer` is a type depends on what is in `io`, so this checks the package once more with the packages that it
// imports, which takes seconds. Only a comparison that calls something with `os.Stdout` gets here.
//
// Parameters:
//   - `expr`: an expression of the package.
//
// Returns:
//   - `bool`: whether it is a type; false as well when nothing tells, as for a package that only another platform has.
func (p *goPackage) isType(expr ast.Expr) bool {

	if p.expressions == nil {
		p.expressions = map[ast.Expr]types.TypeAndValue{}
		imported := importedPackages{}
		loaded, err := packages.Load(&packages.Config{
			Dir: p.folder,
			Mode: packages.NeedName | packages.NeedImports | packages.NeedDeps | packages.NeedSyntax |
				packages.NeedTypes,
		}, ".")
		if err != nil {
			return false
		}
		packages.Visit(loaded, nil, func(pkg *packages.Package) { imported[pkg.PkgPath] = pkg.Types })
		config := types.Config{Importer: imported, Error: func(error) {}}
		_, _ = config.Check(p.folder, p.fset, p.files, &types.Info{Types: p.expressions})
	}

	return p.expressions[expr].IsType()
}

// importedPackages are the packages that the type checker can import, by path. It imports any other as an empty package
// whose name is its path.
//
// That is enough to tell which package a name stands for. For `fmt` and `os` the path is the name. A longer path is a name
// that no source can spell, so a package whose path only ends in `os` neither passes for the real one nor hides it.
type importedPackages map[string]*types.Package

// Import returns the package of a path.
func (i importedPackages) Import(path string) (*types.Package, error) {

	if imported := i[path]; imported != nil {
		return imported, nil
	}
	empty := types.NewPackage(path, path)
	empty.MarkComplete()

	return empty, nil
}
