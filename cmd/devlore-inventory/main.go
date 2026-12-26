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

// frameworkAlone gives Go's type checker pkg/op for the imports of a file, and none of the other packages.
type frameworkAlone struct {
	framework *types.Package // pkg/op, with the functions that announce and nothing else
}

// region EXPORTED METHODS

// region Behaviors

// Import returns pkg/op, or the package unsafe, which has no code.
//
// Parameters:
//   - `importPath`: the import path that a file names.
//
// Returns:
//   - `*types.Package`: the package.
//   - `error`: for every other import path. The type checker goes on without knowing what that package declares.
func (f frameworkAlone) Import(importPath string) (*types.Package, error) {

	switch importPath {
	case f.framework.Path():
		return f.framework, nil
	case types.Unsafe.Path():
		return types.Unsafe, nil
	}
	return nil, fmt.Errorf("the inventory doesn't read %s", importPath)
}

// endregion

// endregion

// startUp follows what a package does when a program starts. That is all that a blank import of it can lead to.
//
// It goes by the names in the package's code. The call of a method leads to that method alone. But once a value gets
// into an interface, or to code that the inventory doesn't read, each method of its type can run. The same goes for a
// value whose type depends on such code. So startUp finds calls that never happen, such as one behind a condition that
// never holds, but it misses none that the package makes.
type startUp struct {
	exposed   map[types.Object]bool   // the types whose methods can all run
	found     bool                    // whether the code that runs names a function of the framework
	framework *types.Package          // pkg/op, with the functions that announce and nothing else
	meanings  types.Info              // what Go's type checker makes of the names and the expressions in the code
	open      []func()                // each reads code that runs, or can run, and that nobody has read so far
	repeated  *ast.ValueSpec          // the last declaration that names a type or a value, for the constants after it
	scope     *types.Scope            // what the package declares
	unused    map[types.Object]func() // each reads what declares a name, as long as nothing that runs uses the name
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

	given := s.typesOf(values)
	for i, name := range names {
		var own []ast.Expr
		if len(values) == len(names) {
			own = values[i : i+1]
		} else if i == 0 {
			own = values
		}
		if slices.ContainsFunc(own, s.calls) {
			s.open = append(s.open, func() { s.read(own...) })
		}

		take := func() {
			if kind != nil {
				s.read(kind)
			}
			s.read(own...)
			if i < len(given) {
				s.give(given[i], s.meanings.TypeOf(name))
			}
		}
		switch ident, isName := name.(*ast.Ident); {
		case !isName:
			s.open = append(s.open, func() { s.read(name) }, take)
		case ident.Name == "_":
		case s.meanings.Defs[ident] == nil:
			s.open = append(s.open, take)
		default:
			s.unused[s.meanings.Defs[ident]] = take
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

// declare takes in a declaration of variables or constants.
//
// Parameters:
//   - `declaration`: the declaration. A constant without a type and a value has those of the constant before it.
func (s *startUp) declare(declaration *ast.ValueSpec) {

	if declaration.Type != nil || len(declaration.Values) > 0 || s.repeated == nil {
		s.repeated = declaration
	}
	names := make([]ast.Expr, len(declaration.Names))
	for i, name := range declaration.Names {
		names[i] = name
	}
	s.assign(names, s.repeated.Type, s.repeated.Values)
}

// doubt takes in an expression whose type the type checker doesn't know, because another package has a part in it.
//
// It can have the type of each part that hands its own type on. A part that nobody knows either has a turn of its own.
//
// Parameters:
//   - `expression`: the expression.
func (s *startUp) doubt(expression ast.Expr) {

	var parts []ast.Expr
	switch t := expression.(type) {
	case *ast.ArrayType:
		parts = []ast.Expr{t.Elt}
	case *ast.BinaryExpr:
		if t.Op.Precedence() != token.EQL.Precedence() { // A comparison is true or false.
			parts = []ast.Expr{t.X, t.Y}
		}
	case *ast.CallExpr:
		parts = []ast.Expr{t.Fun}
		if s.meanings.Types[t.Fun].IsBuiltin() {
			parts = t.Args
		}
	case *ast.IndexExpr:
		if elementOf(s.meanings.TypeOf(t.X)) == nil || s.meanings.Types[t.X].IsType() {
			parts = []ast.Expr{t.X, t.Index}
		}
	case *ast.IndexListExpr:
		parts = []ast.Expr{t.X}
	case *ast.SliceExpr:
		parts = []ast.Expr{t.X}
	case *ast.UnaryExpr:
		parts = []ast.Expr{t.X}
	}

	for _, part := range parts {
		t := s.meanings.TypeOf(part)
		if function, ok := t.(*types.Signature); ok {
			t = function.Results()
		}
		s.expose(t)
	}
}

// expose takes in that each method of a value can run, because nobody can tell which ones the code calls.
//
// The same goes for all that somebody can get from the value: what it holds, and what its methods take and return.
//
// Parameters:
//   - `t`: the value's type, or nil when the type checker doesn't know it.
func (s *startUp) expose(t types.Type) {

	switch t := types.Unalias(t).(type) {
	case *types.Named:
		if s.exposed[t.Obj()] {
			return // The types that it gets for its parameters are exposed where the code names or infers them.
		}
		s.exposed[t.Obj()] = true
		for method := range t.Origin().Methods() {
			s.use(method)
			s.expose(method.Signature())
		}
		s.expose(t.Origin().Underlying())
	case *types.Map:
		s.expose(t.Key())
		s.expose(t.Elem())
	case interface{ Elem() types.Type }:
		s.expose(t.Elem())
	case *types.Struct:
		for field := range t.Fields() {
			s.expose(field.Type())
		}
	case *types.Signature:
		s.expose(t.Params())
		s.expose(t.Results())
	case *types.Tuple:
		for variable := range t.Variables() {
			s.expose(variable.Type())
		}
	}
}

// fill takes in what a literal puts into its fields or its elements.
//
// Parameters:
//   - `literal`: the literal.
func (s *startUp) fill(literal *ast.CompositeLit) {

	kind := underlying(s.meanings.TypeOf(literal))
	if pointer, ok := kind.(*types.Pointer); ok {
		kind = underlying(pointer.Elem()) // Inside another literal, {} can stand for &T{}.
	}
	structure, isStructure := kind.(*types.Struct)
	table, isTable := kind.(*types.Map)

	for i, element := range literal.Elts {
		value, place := element, elementOf(kind)
		pair, hasKey := element.(*ast.KeyValueExpr)
		if hasKey {
			value = pair.Value
		}
		switch {
		case isStructure && hasKey:
			place = s.meanings.TypeOf(pair.Key)
		case isStructure && i < structure.NumFields():
			place = structure.Field(i).Type()
		case isTable && hasKey:
			s.give(s.meanings.TypeOf(pair.Key), table.Key())
		}
		s.give(s.meanings.TypeOf(value), place)
	}
}

// give takes in that the code puts a value into a place, such as a variable, a field or a parameter.
//
// Parameters:
//   - `value`: the value's type, or nil when the type checker doesn't know it.
//   - `place`: the place's type, or nil in the same way.
func (s *startUp) give(value, place types.Type) {

	if known := underlying(place); unknown(known) || types.IsInterface(known) {
		s.expose(value)
	}
}

// hand takes in the values that a part of the code puts into places, such as the arguments of a call.
//
// Parameters:
//   - `node`: the part. For an assignment and a declaration there is assign, because nobody has to use a name.
func (s *startUp) hand(node ast.Node) {

	switch t := node.(type) {
	case *ast.CallExpr:
		called := s.meanings.Types[t.Fun]
		if called.IsBuiltin() && unknown(called.Type) {
			return // The result is a constant, which Go finds without the values.
		}
		for i, value := range s.typesOf(t.Args) {
			s.give(value, parameterOf(called, i))
		}
	case *ast.CompositeLit:
		s.fill(t)
	case *ast.FuncDecl:
		s.returns(t.Body, s.meanings.TypeOf(t.Name))
	case *ast.FuncLit:
		s.returns(t.Body, s.meanings.TypeOf(t))
	case *ast.IndexExpr:
		s.instantiate(t.Index)
		if table, ok := underlying(s.meanings.TypeOf(t.X)).(*types.Map); ok {
			s.give(s.meanings.TypeOf(t.Index), table.Key())
		}
	case *ast.IndexListExpr:
		s.instantiate(t.Indices...)
	case *ast.RangeStmt:
		if t.Tok == token.ASSIGN {
			s.expose(s.meanings.TypeOf(t.X))
		}
	case *ast.SendStmt:
		s.give(s.meanings.TypeOf(t.Value), elementOf(s.meanings.TypeOf(t.Chan)))
	}
}

// instantiate takes in the types that code gives to a generic function or type, which can call any of their methods.
//
// Parameters:
//   - `arguments`: the types, or the index of a list, which counts for nothing.
func (s *startUp) instantiate(arguments ...ast.Expr) {

	for _, argument := range arguments {
		if s.meanings.Types[argument].IsType() {
			s.expose(s.meanings.TypeOf(argument))
		}
	}
}

// lookUp finds what a name stands for that Go's type checker has left out.
//
// It doesn't read the type arguments of a type that it doesn't know, and neither the keys in a literal of such a type.
//
// Parameters:
//   - `name`: the name.
//
// Returns:
//   - `types.Object`: what the package declares by this name at this place, or nil.
func (s *startUp) lookUp(name *ast.Ident) types.Object {

	_, meaning := s.scope.Innermost(name.Pos()).LookupParent(name.Name, name.Pos())
	return meaning
}

// name takes in a name that the code uses.
//
// Parameters:
//   - `name`: the name.
func (s *startUp) name(name *ast.Ident) {

	for argument := range s.meanings.Instances[name].TypeArgs.Types() {
		s.expose(argument)
	}
	meaning := s.meanings.Uses[name]
	if meaning == nil && s.meanings.Defs[name] == nil {
		if meaning = s.lookUp(name); meaning != nil {
			s.expose(meaning.Type())
		}
	}
	s.use(meaning)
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
			read := func() { ast.Inspect(declaration, s.visit) }
			switch {
			case !isFunction:
				read()
			case function.Recv == nil && function.Name.Name == "init":
				s.open = append(s.open, read)
			default:
				s.unused[s.meanings.Defs[function.Name]] = read
			}
		}
	}

	for len(s.open) > 0 && !s.found {
		read := s.open[len(s.open)-1]
		s.open = s.open[:len(s.open)-1]
		read()
	}
	return s.found
}

// read reads expressions in the code that runs, or can run.
//
// Parameters:
//   - `expressions`: the expressions.
func (s *startUp) read(expressions ...ast.Expr) {

	for _, expression := range expressions {
		ast.Inspect(expression, s.visit)
	}
}

// returns takes in what a function gives to its results.
//
// Parameters:
//   - `body`: the function's body, or nil when it has none.
//   - `function`: its type.
func (s *startUp) returns(body *ast.BlockStmt, function types.Type) {

	signature, ok := function.(*types.Signature)
	if body == nil || !ok {
		return
	}
	ast.Inspect(body, func(node ast.Node) bool {
		if end, ok := node.(*ast.ReturnStmt); ok {
			for i, value := range s.typesOf(end.Results) {
				if i < signature.Results().Len() {
					s.give(value, signature.Results().At(i).Type())
				}
			}
		}
		_, isBody := node.(*ast.FuncLit)
		return !isBody
	})
}

// typesOf lists the types of values.
//
// Parameters:
//   - `values`: the values. A call can give several.
//
// Returns:
//   - `[]types.Type`: the type of each value, or nil for one that the type checker doesn't know.
func (s *startUp) typesOf(values []ast.Expr) []types.Type {

	var all []types.Type
	for _, value := range values {
		t := s.meanings.TypeOf(value)
		several, ok := t.(*types.Tuple)
		if !ok {
			all = append(all, t)
		}
		for variable := range several.Variables() {
			all = append(all, variable.Type())
		}
	}
	return all
}

// use takes in that the code names something. What it names can run then.
//
// Parameters:
//   - `meaning`: what the name stands for, or nil when nobody knows.
func (s *startUp) use(meaning types.Object) {

	if meaning == nil {
		return
	}
	if function, ok := meaning.(*types.Func); ok {
		meaning = function.Origin()
	}
	s.found = s.found || meaning.Pkg() == s.framework
	if read, ok := s.unused[meaning]; ok {
		delete(s.unused, meaning)
		s.open = append(s.open, read)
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
		return false
	case *ast.Ident:
		s.name(t)
	case *ast.KeyValueExpr:
		if key, ok := t.Key.(*ast.Ident); ok && s.meanings.Uses[key] == nil {
			switch s.lookUp(key).(type) {
			case *types.Const, *types.Var:
			default:
				s.read(t.Value) // The key names a field, because no function and no type can be a key.
				return false
			}
		}
	case *ast.SelectorExpr:
		if s.meanings.Uses[t.Sel] == nil {
			s.read(t.X) // Only the other package knows what the second name stands for.
			return false
		}
	case *ast.TypeSpec:
		s.unused[s.meanings.Defs[t.Name]] = func() { s.read(t.Type) }
		return false
	case *ast.ValueSpec:
		s.declare(t)
		return false
	}
	if expression, ok := node.(ast.Expr); ok && unknown(s.meanings.TypeOf(expression)) {
		s.doubt(expression)
	}
	s.hand(node)
	return true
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

// elementOf finds the type of what a list, a map or a channel holds.
//
// Parameters:
//   - `t`: the type of the list, the map or the channel.
//
// Returns:
//   - `types.Type`: the type, or nil when `t` is something else.
func elementOf(t types.Type) types.Type {

	if holder, ok := underlying(t).(interface{ Elem() types.Type }); ok {
		return holder.Elem()
	}
	return nil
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
		reader := gosource.Reader{Folder: root}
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

// parameterOf finds the type of the place that an argument of a call fills.
//
// A list for all that a variadic parameter takes counts like one element. Its values got into their places before.
//
// Parameters:
//   - `called`: what the call names: a function, or the type of a conversion.
//   - `i`: which argument it is, counted from 0.
//
// Returns:
//   - `types.Type`: the type, or nil when the type checker doesn't know it, or when the function takes fewer arguments.
func parameterOf(called types.TypeAndValue, i int) types.Type {

	if called.IsType() {
		return called.Type
	}
	signature, ok := underlying(called.Type).(*types.Signature)
	if !ok || signature.TypeParams().Len() > 0 {
		return nil
	}
	last := signature.Params().Len() - 1
	if signature.Variadic() && i >= last {
		return elementOf(signature.Params().At(last).Type())
	}
	if i > last {
		return nil
	}
	return signature.Params().At(i).Type()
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
		Defs: map[*ast.Ident]types.Object{}, Instances: map[*ast.Ident]types.Instance{},
		Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{},
	}
	config := types.Config{Error: func(error) {}, Importer: frameworkAlone{op}}
	//nolint:errcheck // diagnose-ignored-error: lacks other code; see docs/architecture/2.8-eventing-infrastructure.md
	declared, _ := config.Check("inventory", fileSet, files, &meanings)

	start := startUp{
		exposed: map[types.Object]bool{}, framework: op, meanings: meanings, scope: declared.Scope(),
		unused: map[types.Object]func(){},
	}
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

// underlying finds the type behind a type's name.
//
// Parameters:
//   - `t`: the type, or nil when the type checker doesn't know it.
//
// Returns:
//   - `types.Type`: the type without a name, or nil.
func underlying(t types.Type) types.Type {

	if t == nil {
		return nil
	}
	return t.Underlying()
}

// unknown reports whether the type checker doesn't know a type, because another package has a part in it.
//
// Parameters:
//   - `t`: what the type checker has for the type.
//
// Returns:
//   - `bool`: true when that's nothing.
func unknown(t types.Type) bool {

	return t == nil || t == types.Typ[types.Invalid]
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
