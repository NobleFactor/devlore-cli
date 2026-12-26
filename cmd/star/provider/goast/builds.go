// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/NobleFactor/devlore-cli/cmd/star/provider/goast/gosource"
	"github.com/NobleFactor/devlore-cli/pkg/op"
)

// generatedFolder is the folder in a provider's one that holds the package with the generated code.
const generatedFolder = "gen"

// region EXPORTED METHODS

// region Behaviors

// Fallible actions

// Builds reads what a package declares, once for all systems of the products on which it declares the same.
//
// Go's own type checker tells which type each spelling stands for. A file can import a package by another name, and a
// package can give a type an alias, so two files can spell one type in two ways, and two types in the same way. The
// alias can even stand for another type on another system.
//
// +devlore:defaults leaveOut=
//
// Parameters:
//   - `folder`: the package's folder. The folders in it hold other packages.
//   - `leaveOut`: the names of files to read the package without (default: none).
//
// Returns:
//   - `[]BuildResult`: the builds. Most packages declare the same on every system, and have one build.
//   - `error`: what [gosource.Reader.Builds] fails with, or the mistakes that Go finds in the declarations. One in the
//     value of a variable or a constant isn't among them, because it can be about a file that was left out.
func (p *Provider) Builds(folder string, leaveOut []string) ([]BuildResult, error) {

	reader := gosource.Reader{Folder: folder}
	builds, err := reader.Builds(folder, func(name string) bool { return slices.Contains(leaveOut, name) })
	if err != nil {
		return nil, fmt.Errorf("goast.builds: %w", err)
	}

	results := make([]BuildResult, 0, len(builds))
	for _, build := range builds {
		for systems := build.Systems; len(systems) > 0; {
			result, err := readBuild(&reader, folder, systems, build)
			if err != nil && (len(builds) > 1 || len(systems) < len(build.Systems)) {
				err = fmt.Errorf("for %s: %w", strings.Join(systems, ", "), err)
			}
			if err != nil {
				return nil, fmt.Errorf("goast.builds: %w", err)
			}
			results = append(results, result)
			systems = without(systems, result.Systems)
		}
	}
	return results, nil
}

// Mistakes lets Go's type checker read generated files with the files by hand, and lists what Go wouldn't compile.
//
// +devlore:defaults leaveOut=
//
// Parameters:
//   - `folder`: the folder of the package that the files are generated for.
//   - `files`: the text of each generated file, by its path in the folder. A file can be in the package itself, in the
//     package in the folder gen, or in the tests of that one.
//   - `leaveOut`: the paths in the folder of files to act without (default: none).
//
// Returns:
//   - `[]string`: the mistakes in the generated files, each with its place, or none.
//   - `error`: a file that can't be read, or a syntax error in one.
func (p *Provider) Mistakes(folder string, files map[string]string, leaveOut []string) ([]string, error) {

	reader := gosource.Reader{Folder: folder}
	byHand := map[string][]string{} // by system
	for _, below := range []string{"", generatedFolder} {
		builds, err := reader.Builds(filepath.Join(folder, below), func(name string) bool {
			return slices.Contains(leaveOut, path.Join(below, name))
		})
		if err != nil && (below == "" || !errors.Is(err, fs.ErrNotExist)) {
			return nil, fmt.Errorf("goast.mistakes: %w", err)
		}
		for _, build := range builds {
			for _, system := range build.Systems {
				byHand[system] = append(byHand[system], build.Files...)
			}
		}
	}

	for systems := slices.Sorted(maps.Keys(byHand)); len(systems) > 0; {
		var same []string // the systems with the files of the first one
		for _, system := range systems {
			if slices.Equal(byHand[system], byHand[systems[0]]) {
				same = append(same, system)
			}
		}
		mistakes, checked, err := mistakesOn(&reader, same, folder, byHand[systems[0]], files)
		if err != nil {
			return nil, fmt.Errorf("goast.mistakes: %w", err)
		}
		if len(mistakes) > 0 {
			return mistakes, nil
		}
		systems = without(systems, checked)
	}
	return nil, nil
}

// Actions

// CompilesEverywhere reports whether a file's name lets Go compile the file on every system of the products.
//
// Parameters:
//   - `name`: the file's name, or its path. The file doesn't have to be there.
//
// Returns:
//   - `bool`: what [gosource.CompilesEverywhere] finds.
func (p *Provider) CompilesEverywhere(name string) bool {

	return gosource.CompilesEverywhere(name)
}

// endregion

// endregion

// region SUPPORTING TYPES

// BuildResult describes a package as Go compiles it for one or more systems.
type BuildResult struct {
	Systems    []string            `starlark:"systems"`     // the systems, such as linux/arm64
	Name       string              `starlark:"name"`        // the package's name, or "" when no file tells it
	ImportPath string              `starlark:"import_path"` // the package's import path, or "" without any files
	Imports    []string            `starlark:"imports"`     // the folders of what it needs from its own module
	Types      []DeclarationResult `starlark:"types"`       // the types that it declares
	Functions  []FunctionResult    `starlark:"functions"`   // its functions, without the methods
}

// DeclarationResult describes a type that a package declares.
type DeclarationResult struct {
	Name       string            `starlark:"name"`        // the type's name
	Exported   bool              `starlark:"exported"`    // whether Go exports the name
	ScriptName string            `starlark:"script_name"` // what a script calls it, by [op.CamelToSnake]
	Alias      string            `starlark:"alias"`       // for an alias, the name of the type that it stands for
	Doc        string            `starlark:"doc"`         // the comment that documents it, without slashes
	TypeParams []TypeParamDetail `starlark:"type_params"` // its type parameters, as in [FunctionResult]
	Embedded   []TypeResult      `starlark:"embedded"`    // for a struct, the types that it embeds
	Methods    []FunctionResult  `starlark:"methods"`     // its methods, but none for an alias
}

// FunctionResult describes a function or a method.
type FunctionResult struct {
	Name       string            `starlark:"name"`        // its name
	Exported   bool              `starlark:"exported"`    // whether Go exports the name
	ScriptName string            `starlark:"script_name"` // what a script calls it, by [op.CamelToSnake]
	Doc        string            `starlark:"doc"`         // the comment that documents it, without slashes
	TypeParams []TypeParamDetail `starlark:"type_params"` // its type parameters, with the types that each one allows
	Params     []ParamResult     `starlark:"params"`      // its parameters, one for each name
	Results    []TypeResult      `starlark:"results"`     // the types of its results, one for each name
}

// ParamResult describes a parameter.
type ParamResult struct {
	Name       string     `starlark:"name"`        // its name, or "" when it has none
	ScriptName string     `starlark:"script_name"` // what a script calls it, by [op.CamelToSnake]
	Type       TypeResult `starlark:"type"`        // its type, which is a list when it is variadic
	Variadic   bool       `starlark:"variadic"`    // whether it takes all the arguments that are left
}

// TypeResult tells which type an expression in Go source stands for.
//
// A type from another package has the package's import path in its name, as in *example.com/module/pkg/op.Graph. The
// type itself stands in place of an alias, and no parentheses are left.
type TypeResult struct {
	Name    string   `starlark:"name"`    // the type, without an array's length and a channel's direction
	Parts   []string `starlark:"parts"`   // the named types that it is made of: itself, what it holds, what it embeds
	Context bool     `starlark:"context"` // whether one of its parts can serve as a context.Context, by any name
}

// describer describes types as a package sees them, which needs no import path for its own.
type describer struct {
	own     *types.Package   // the package
	context *types.Interface // the interface context.Context
}

// region UNEXPORTED METHODS

// region Behaviors

// allowed names the types that a type parameter can stand for.
//
// Parameters:
//   - `constraint`: its constraint, or a part of one.
//
// Returns:
//   - `[]string`: the types that the constraint lists, one by one, whatever interface has them. For a constraint that
//     lists none, because it only asks for methods, its own name.
func (d describer) allowed(constraint types.Type) []string {

	names := []string{}
	switch t := types.Unalias(constraint).Underlying().(type) {
	case *types.Union:
		for term := range t.Terms() {
			for _, name := range d.allowed(term.Type()) {
				if term.Tilde() {
					name = "~" + name
				}
				names = append(names, name)
			}
		}
		return names
	case *types.Interface:
		for member := range t.EmbeddedTypes() {
			if methods, ok := member.Underlying().(*types.Interface); !ok || !methods.IsMethodSet() {
				names = append(names, d.allowed(member)...)
			}
		}
	}
	if len(names) == 0 {
		names = append(names, d.nameOf(constraint))
	}
	return names
}

// declaration describes a type that the package declares.
//
// Parameters:
//   - `declared`: the type's name.
//   - `comments`: the comments that document the type and its methods.
//
// Returns:
//   - `DeclarationResult`: the type.
func (d describer) declaration(declared types.Object, comments map[types.Object]*ast.CommentGroup) DeclarationResult {

	result := DeclarationResult{
		Name:       declared.Name(),
		Exported:   declared.Exported(),
		ScriptName: op.CamelToSnake(declared.Name()),
		Doc:        commentGroupRaw(comments[declared]),
	}
	switch t := declared.Type().(type) {
	case *types.Alias:
		result.TypeParams = d.typeParams(t.TypeParams())
		result.Alias = d.nameOf(t)
	case *types.Named:
		result.TypeParams = d.typeParams(t.TypeParams())
		if structure, ok := t.Underlying().(*types.Struct); ok {
			for field := range structure.Fields() {
				if field.Embedded() {
					result.Embedded = append(result.Embedded, d.describe(field.Type()))
				}
			}
		}
		for method := range t.Methods() {
			result.Methods = append(result.Methods, d.function(method, comments))
		}
	}
	return result
}

// describe describes a type.
//
// Parameters:
//   - `t`: the type.
//
// Returns:
//   - `TypeResult`: its name and its parts.
func (d describer) describe(t types.Type) TypeResult {

	result := TypeResult{Name: d.nameOf(t), Parts: []string{}}
	for _, part := range partsOf(t, map[*types.TypeName]bool{}) {
		switch t := part.(type) {
		case *types.Named:
			result.Parts = append(result.Parts, d.objectName(t.Obj()))
		case *types.Basic, *types.TypeParam:
			result.Parts = append(result.Parts, d.nameOf(t))
		}
		result.Context = result.Context || types.Implements(part, d.context)
	}
	return result
}

// function describes a function or a method.
//
// Parameters:
//   - `function`: the function.
//   - `comments`: the comments that document the package's declarations.
//
// Returns:
//   - `FunctionResult`: the function.
func (d describer) function(function *types.Func, comments map[types.Object]*ast.CommentGroup) FunctionResult {

	signature := function.Signature()
	result := FunctionResult{
		Name:       function.Name(),
		Exported:   function.Exported(),
		ScriptName: op.CamelToSnake(function.Name()),
		Doc:        commentGroupRaw(comments[function]),
		TypeParams: d.typeParams(signature.TypeParams()),
	}
	for i := range signature.Params().Len() {
		param := signature.Params().At(i)
		result.Params = append(result.Params, ParamResult{
			Name:       param.Name(),
			ScriptName: op.CamelToSnake(param.Name()),
			Type:       d.describe(param.Type()),
			Variadic:   signature.Variadic() && i == signature.Params().Len()-1,
		})
	}
	for value := range signature.Results().Variables() {
		result.Results = append(result.Results, d.describe(value.Type()))
	}
	return result
}

// nameOf names a type.
//
// Parameters:
//   - `t`: the type.
//
// Returns:
//   - `string`: what [TypeResult] has for a name.
func (d describer) nameOf(t types.Type) string {

	t = types.Unalias(t)
	switch t := t.(type) {
	case *types.Array:
		return "[]" + d.nameOf(t.Elem())
	case *types.Chan:
		return "chan " + d.nameOf(t.Elem())
	case *types.Interface:
		if t.Empty() {
			return "any"
		}
	case *types.Map:
		return "map[" + d.nameOf(t.Key()) + "]" + d.nameOf(t.Elem())
	case *types.Named:
		name, arguments := d.objectName(t.Obj()), []string{}
		for argument := range t.TypeArgs().Types() {
			arguments = append(arguments, d.nameOf(argument))
		}
		if len(arguments) > 0 {
			name += "[" + strings.Join(arguments, ", ") + "]"
		}
		return name
	case *types.Pointer:
		return "*" + d.nameOf(t.Elem())
	case *types.Slice:
		return "[]" + d.nameOf(t.Elem())
	}
	return types.TypeString(t, types.RelativeTo(d.own))
}

// objectName names a declared type, without the types that it gets for its type parameters.
//
// Parameters:
//   - `declared`: the type's name.
//
// Returns:
//   - `string`: the name, after the import path of its package unless that is the describer's own.
func (d describer) objectName(declared *types.TypeName) string {

	if declared.Pkg() == nil || declared.Pkg() == d.own {
		return declared.Name()
	}
	return declared.Pkg().Path() + "." + declared.Name()
}

// typeParams describes type parameters.
//
// Parameters:
//   - `list`: the type parameters, or nil for none.
//
// Returns:
//   - `[]TypeParamDetail`: each type parameter, with the types that it can stand for.
func (d describer) typeParams(list *types.TypeParamList) []TypeParamDetail {

	var result []TypeParamDetail
	for param := range list.TypeParams() {
		result = append(result, TypeParamDetail{Name: param.Obj().Name(), Constraint: d.allowed(param.Constraint())})
	}
	return result
}

// endregion

// endregion

// endregion

// region HELPER FUNCTIONS

// documented finds the comments that document the functions, the methods and the types in files.
//
// Parameters:
//   - `files`: the files.
//   - `meanings`: what Go's type checker makes of the names that the files declare.
//
// Returns:
//   - `map[types.Object]*ast.CommentGroup`: the comment of each one that the files declare, or nil without a comment.
func documented(files []*ast.File, meanings map[*ast.Ident]types.Object) map[types.Object]*ast.CommentGroup {

	comments := map[types.Object]*ast.CommentGroup{}
	for _, file := range files {
		for _, declaration := range file.Decls {
			switch t := declaration.(type) {
			case *ast.FuncDecl:
				comments[meanings[t.Name]] = t.Doc
			case *ast.GenDecl:
				for _, spec := range t.Specs {
					if named, ok := spec.(*ast.TypeSpec); ok {
						comments[meanings[named.Name]] = typeSpecDoc(named, t)
					}
				}
			}
		}
	}
	return comments
}

// inValue reports whether a place is in the value of a variable or a constant that a file declares.
//
// Parameters:
//   - `files`: the files.
//   - `place`: the place.
//
// Returns:
//   - `bool`: whether it is.
func inValue(files []*ast.File, place token.Pos) bool {

	for _, file := range files {
		for _, declaration := range file.Decls {
			group, ok := declaration.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range group.Specs {
				if declared, ok := spec.(*ast.ValueSpec); ok && slices.ContainsFunc(declared.Values,
					func(value ast.Expr) bool { return value.Pos() <= place && place < value.End() }) {
					return true
				}
			}
		}
	}
	return false
}

// mistakesOn checks generated files as Go compiles them for the first of some systems.
//
// Parameters:
//   - `reader`: finds the files of the imported packages.
//   - `systems`: the systems. Go compiles the same files by hand for all of them.
//   - `folder`: the folder of the package that the files are generated for.
//   - `byHand`: the paths of the files that Go compiles beside them.
//   - `generated`: the text of each generated file, by its path in the folder.
//
// Returns:
//   - `mistakes`: the mistakes in the generated files, each with its place.
//   - `checked`: without a mistake, the systems on which that goes for them, because all their names mean the same.
//   - `err`: a file that can't be read, a syntax error, or why the go command failed.
func mistakesOn(
	reader *gosource.Reader, systems []string, folder string, byHand []string, generated map[string]string,
) (mistakes, checked []string, err error) {

	texts := map[string]string{}
	for name, text := range generated {
		texts[filepath.Join(folder, name)] = text
	}
	names := slices.Concat(byHand, slices.Sorted(maps.Keys(texts))) // Go names the later one of two that collide.
	files, err := readFiles(names, texts)
	if err != nil {
		return nil, nil, err
	}

	l := loader{system: systems[0]}
	own, err := l.list(folder, files)
	if err != nil {
		return nil, nil, err
	}
	var packageFiles, generatedFiles, testFiles []*ast.File
	for i, name := range names {
		switch {
		case filepath.Dir(name) == filepath.Clean(folder):
			packageFiles = append(packageFiles, files[i])
		case strings.HasSuffix(name, "_test.go"):
			testFiles = append(testFiles, files[i])
		default:
			generatedFiles = append(generatedFiles, files[i])
		}
	}
	packages := []*loadedPackage{
		l.check(own, packageFiles, false),
		l.check(own+"/"+generatedFolder, generatedFiles, true),
		l.check(own+"/"+generatedFolder+"_test", testFiles, true),
	}

	for _, one := range packages {
		for _, mistake := range one.mistakes {
			if _, ok := texts[places.Position(mistake.Pos).Filename]; ok {
				mistakes = append(mistakes, mistake.Error())
			}
		}
	}
	if len(mistakes) > 0 {
		return mistakes, nil, nil
	}
	checked, err = l.sameOn(reader, systems, packages...)
	return nil, checked, err
}

// partsOf lists the types that a type is made of.
//
// A pointer, a list, a map or a channel is made of what it holds, and a struct or an interface of what it embeds. A
// struct's other fields don't count, because a caller can leave them out. A function's parameters and results don't
// either.
//
// Parameters:
//   - `t`: the type.
//   - `seen`: the declared types that led here, so that a type in itself has an end.
//
// Returns:
//   - `[]types.Type`: the type itself, and then the others, without an alias.
func partsOf(t types.Type, seen map[*types.TypeName]bool) []types.Type {

	parts := []types.Type{types.Unalias(t)}
	add := func(inner types.Type) { parts = append(parts, partsOf(inner, seen)...) }
	switch t := parts[0].(type) {
	case *types.Named:
		for argument := range t.TypeArgs().Types() {
			add(argument)
		}
		if !seen[t.Obj()] {
			seen[t.Obj()] = true
			add(t.Underlying())
		}
	case *types.Map:
		add(t.Key())
		add(t.Elem())
	case interface{ Elem() types.Type }:
		add(t.Elem())
	case *types.Struct:
		for field := range t.Fields() {
			if field.Embedded() {
				add(field.Type())
			}
		}
	case *types.Interface:
		for member := range t.EmbeddedTypes() {
			add(member)
		}
	}
	return parts
}

// readBuild reads what the files of one build declare on the first of some systems.
//
// Parameters:
//   - `reader`: finds the files of the imported packages.
//   - `folder`: the package's folder.
//   - `systems`: those systems of the build that nobody has read the package for.
//   - `build`: the build.
//
// Returns:
//   - `BuildResult`: what the files declare, in their order, with those of the systems on which they declare the same.
//   - `error`: what [Provider.Builds] fails with, without the build's systems.
func readBuild(
	reader *gosource.Reader, folder string, systems []string, build gosource.Build,
) (BuildResult, error) {

	result := BuildResult{Systems: systems, Name: build.Name}
	if len(build.Files) == 0 {
		return result, nil
	}
	files, err := readFiles(build.Files, nil)
	if err != nil {
		return BuildResult{}, err
	}

	l := loader{system: systems[0]}
	if result.ImportPath, err = l.list(folder, files); err != nil {
		return BuildResult{}, err
	}
	own := l.check(result.ImportPath, files, false)
	for _, mistake := range own.mistakes {
		if !inValue(files, mistake.Pos) {
			err = errors.Join(err, mistake)
		}
	}
	if err != nil {
		return BuildResult{}, err
	}
	if result.Systems, err = l.sameOn(reader, systems, own); err != nil {
		return BuildResult{}, err
	}
	result.Imports = l.foldersBeside(result.ImportPath)

	d, comments := describer{own: own.found}, documented(files, own.meanings.Defs)
	if d.context, err = l.contextType(); err != nil {
		return BuildResult{}, err
	}
	inOrder := func(a, b types.Object) int { return cmp.Compare(a.Pos(), b.Pos()) }
	for _, declared := range slices.SortedFunc(maps.Keys(comments), inOrder) {
		if declared.Name() == "_" {
			continue // Go lets nobody use it.
		}
		switch t := declared.(type) {
		case *types.Func:
			if t.Signature().Recv() == nil {
				result.Functions = append(result.Functions, d.function(t, comments))
			}
		case *types.TypeName:
			result.Types = append(result.Types, d.declaration(t, comments))
		}
	}
	return result, nil
}

// readFiles reads Go files with their comments.
//
// Parameters:
//   - `names`: the paths of the files.
//   - `texts`: the text of each file that isn't to be read from the disk, by its path.
//
// Returns:
//   - `[]*ast.File`: the files, in their order.
//   - `error`: a file that can't be read, or its first syntax errors.
func readFiles(names []string, texts map[string]string) ([]*ast.File, error) {

	files := make([]*ast.File, 0, len(names))
	for _, name := range names {
		var source any // nil stands for the file on the disk.
		if text, ok := texts[name]; ok {
			source = text
		}
		file, err := parser.ParseFile(places, name, source, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

// without lists the systems that are left.
//
// Parameters:
//   - `systems`: the systems.
//   - `done`: those to leave out.
//
// Returns:
//   - `[]string`: the others, in their order.
func without(systems, done []string) []string {

	return slices.DeleteFunc(slices.Clone(systems), func(system string) bool { return slices.Contains(done, system) })
}

// endregion
