// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"fmt"
	"go/ast"
	"go/types"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/NobleFactor/devlore-cli/cmd/star/provider/goast/gosource"
	"github.com/NobleFactor/devlore-cli/pkg/op"
)

// region EXPORTED METHODS

// region Behaviors

// Fallible actions

// Builds reads what a package declares, once for each set of files that Go compiles for a system of the products.
//
// Each type is the one that its spelling stands for. A file can import a package by another name, and a package can
// give a type an alias, so two files can spell one type in two ways, and two types in the same way.
//
// +devlore:defaults leaveOut=
//
// Parameters:
//   - `path`: the package's folder. The folders in it hold other packages.
//   - `leaveOut`: the names of files to read the package without (default: none).
//
// Returns:
//   - `[]BuildResult`: the builds. Most packages have the same files on every system, and one build.
//   - `error`: what [gosource.Builds] fails with, a syntax error in a file that Go compiles, a type that is declared
//     twice or that can't be resolved, or a method of a type that the package doesn't declare.
func (p *Provider) Builds(path string, leaveOut []string) ([]BuildResult, error) {

	builds, err := gosource.Builds(path, func(name string) bool { return slices.Contains(leaveOut, name) })
	if err != nil {
		return nil, fmt.Errorf("goast.builds: %w", err)
	}

	results := make([]BuildResult, 0, len(builds))
	for _, build := range builds {
		result, err := p.readBuild(build)
		if err != nil && len(builds) > 1 {
			err = fmt.Errorf("for %s: %w", strings.Join(build.Systems, ", "), err)
		}
		if err != nil {
			return nil, fmt.Errorf("goast.builds: %w", err)
		}
		results = append(results, result)
	}
	return results, nil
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

// region UNEXPORTED METHODS

// region Behaviors

// readBuild reads the files of one build.
//
// Parameters:
//   - `build`: the build.
//
// Returns:
//   - `BuildResult`: what its files declare, in their order.
//   - `error`: what [Provider.Builds] fails with, without the build's systems.
func (p *Provider) readBuild(build gosource.Build) (BuildResult, error) {

	var declarations []declaredType
	var values []string
	sources := make([]*parsedFile, 0, len(build.Files))
	for _, file := range build.Files {
		source, err := p.parsedEntry(file)
		if err != nil {
			return BuildResult{}, err
		}
		sources = append(sources, source)
		declarations = append(declarations, typesIn(source)...)
		values = append(values, valuesIn(source)...)
	}
	declared, err := byName(declarations)
	if err != nil {
		return BuildResult{}, err
	}
	functions, err := functionsIn(sources, declared)
	if err != nil {
		return BuildResult{}, err
	}

	result := BuildResult{Systems: build.Systems, Name: build.Name, Functions: functions[""], Values: values}
	for _, declaration := range declarations {
		described, err := typeReader{declared: declared}.at(declaration).declaration(declaration)
		if err != nil {
			return BuildResult{}, err
		}
		described.Methods = functions[described.Name]
		result.Types = append(result.Types, described)
	}
	return result, nil
}

// endregion

// endregion

// region SUPPORTING TYPES

// BuildResult describes a package as Go compiles it for one or more systems.
type BuildResult struct {
	Systems   []string            `starlark:"systems"`   // the systems, such as linux/arm64
	Name      string              `starlark:"name"`      // the package's name, or "" when none of its files tells
	Types     []DeclarationResult `starlark:"types"`     // the types that it declares
	Functions []FunctionResult    `starlark:"functions"` // its functions, without the methods
	Values    []string            `starlark:"values"`    // the names of its variables and constants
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
	Name  string   `starlark:"name"`  // the type, without an array's length and a channel's direction
	Parts []string `starlark:"parts"` // the named types that it is made of: itself, what it holds, what it embeds
}

// declaredType is the declaration of a type, and the file that has it.
type declaredType struct {
	group  *ast.GenDecl  // the declarations that it is one of
	source *parsedFile   // the file, with the imports that the declaration uses
	spec   *ast.TypeSpec // the declaration
}

// region UNEXPORTED METHODS

// region State management

// place tells where the declaration is.
//
// Returns:
//   - `string`: its file, line and column.
func (t declaredType) place() string {

	return t.source.fset.Position(t.spec.Pos()).String()
}

// endregion

// endregion

// typeReader resolves the types that one Go file spells.
//
// It knows the types that the file's own package declares, and only the names of the others.
type typeReader struct {
	source   *parsedFile             // the file
	declared map[string]declaredType // the types that the package declares, by name
	generic  map[string]TypeResult   // what the type parameters of the declaration that it reads stand for
	open     []*ast.TypeSpec         // the declarations that led here, so that a type in itself has an end
}

// region UNEXPORTED METHODS

// region Behaviors

// Fallible actions

// allowed names the types that a type parameter can stand for.
//
// The members of an interface count one by one, and so do those of an interface that the package declares.
//
// Parameters:
//   - `constraints`: the constraint, or parts of one.
//
// Returns:
//   - `[]string`: the types that it lists. One that it only describes, by its methods, isn't among them.
//   - `error`: a type that can't be resolved.
func (r typeReader) allowed(constraints ...ast.Expr) ([]string, error) {

	names := []string{}
	for _, expr := range constraints {
		reader, members := r, []ast.Expr{}
		switch t := ast.Unparen(expr).(type) {
		case *ast.BinaryExpr:
			members = append(members, t.X, t.Y)
		case *ast.InterfaceType:
			for _, member := range t.Methods.List {
				if len(member.Names) == 0 {
					members = append(members, member.Type)
				}
			}
		case *ast.Ident:
			if declaration, found := r.constraint(t.Name); found {
				reader, members = r.at(declaration), append(members, declaration.spec.Type)
			}
		}

		if len(members) == 0 {
			resolved, err := r.read(expr)
			if err != nil {
				return nil, err
			}
			names = append(names, resolved.Name)
			continue
		}
		inner, err := reader.allowed(members...)
		if err != nil {
			return nil, err
		}
		names = append(names, inner...)
	}
	return names, nil
}

// compose resolves types, and puts their names into the name of the type that holds them.
//
// Parameters:
//   - `format`: the holder's name, with a %s for each type.
//   - `held`: the types.
//
// Returns:
//   - `TypeResult`: the holder, with the parts of all that it holds.
//   - `error`: a type that can't be resolved.
func (r typeReader) compose(format string, held ...ast.Expr) (TypeResult, error) {

	names, parts := []any{}, []string{}
	for _, expr := range held {
		inner, err := r.read(expr)
		if err != nil {
			return TypeResult{}, err
		}
		names = append(names, inner.Name)
		parts = append(parts, inner.Parts...)
	}
	return TypeResult{Name: fmt.Sprintf(format, names...), Parts: parts}, nil
}

// declaration describes the type that the reader is at.
//
// Parameters:
//   - `t`: its declaration.
//
// Returns:
//   - `DeclarationResult`: the type, without its methods.
//   - `error`: a type that can't be resolved.
func (r typeReader) declaration(t declaredType) (DeclarationResult, error) {

	result := DeclarationResult{
		Name:       t.spec.Name.Name,
		Exported:   t.spec.Name.IsExported(),
		ScriptName: op.CamelToSnake(t.spec.Name.Name),
		Doc:        commentGroupRaw(typeSpecDoc(t.spec, t.group)),
	}
	var err error
	if result.TypeParams, err = r.typeParams(t.spec.TypeParams); err != nil {
		return DeclarationResult{}, err
	}

	if t.spec.Assign.IsValid() {
		meaning, err := r.read(t.spec.Type)
		if err != nil {
			return DeclarationResult{}, err
		}
		result.Alias = meaning.Name
		return result, nil
	}

	if structType, ok := ast.Unparen(t.spec.Type).(*ast.StructType); ok {
		if result.Embedded, err = r.embedded(structType.Fields); err != nil {
			return DeclarationResult{}, err
		}
	}
	return result, nil
}

// embedded resolves the types that a struct or an interface embeds.
//
// Parameters:
//   - `members`: the fields of the struct, or the methods of the interface.
//
// Returns:
//   - `[]TypeResult`: the types of the members without a name.
//   - `error`: a type that can't be resolved.
func (r typeReader) embedded(members *ast.FieldList) ([]TypeResult, error) {

	result := []TypeResult{}
	for _, member := range members.List {
		if len(member.Names) > 0 {
			continue
		}
		resolved, err := r.read(member.Type)
		if err != nil {
			return nil, err
		}
		result = append(result, resolved)
	}
	return result, nil
}

// function describes a function, and finds the type that it is a method of.
//
// Parameters:
//   - `function`: its declaration.
//
// Returns:
//   - `string`: the name of the type, or "" for a function that is no method.
//   - `FunctionResult`: the function.
//   - `error`: a type that can't be resolved, or a method of a type that the package doesn't declare.
func (r typeReader) function(function *ast.FuncDecl) (string, FunctionResult, error) {

	r.generic = themselves(slices.Concat(typeParamNames(function.Type.TypeParams), typeArguments(function.Recv)))
	owner, err := r.owner(function)
	if err != nil {
		return "", FunctionResult{}, err
	}

	result := FunctionResult{
		Name:       function.Name.Name,
		Exported:   function.Name.IsExported(),
		ScriptName: op.CamelToSnake(function.Name.Name),
		Doc:        commentGroupRaw(function.Doc),
	}
	if result.TypeParams, err = r.typeParams(function.Type.TypeParams); err != nil {
		return "", FunctionResult{}, err
	}
	if result.Params, err = r.params(function.Type.Params); err != nil {
		return "", FunctionResult{}, err
	}
	results, err := r.params(function.Type.Results)
	for _, named := range results {
		result.Results = append(result.Results, named.Type)
	}
	return owner, result, err
}

// imported resolves a name with a package before it, such as op.Graph.
//
// Parameters:
//   - `selector`: the name.
//
// Returns:
//   - `TypeResult`: the type, with the package's import path.
//   - `error`: a package that none of the file's imports explains, or that several can be.
func (r typeReader) imported(selector *ast.SelectorExpr) (TypeResult, error) {

	place, qualifier := r.source.fset.Position(selector.Pos()), types.ExprString(selector.X)
	paths := importsByName(r.source.node)[qualifier]
	switch len(paths) {
	case 0:
		return TypeResult{}, fmt.Errorf("%s: no import is called %s: write the name before its path", place, qualifier)
	case 1:
		name := paths[0] + "." + selector.Sel.Name
		return TypeResult{Name: name, Parts: []string{name}}, nil
	default:
		return TypeResult{}, fmt.Errorf("%s: %s can be %s: write the name before each path",
			place, qualifier, strings.Join(paths, " or "))
	}
}

// instance resolves a generic type with the types that it gets for its type parameters.
//
// Parameters:
//   - `generic`: the generic type.
//   - `arguments`: the types that it gets.
//
// Returns:
//   - `TypeResult`: the type with its arguments, as in View[string]. For an alias, the type that it stands for.
//   - `error`: a type that can't be resolved.
func (r typeReader) instance(generic ast.Expr, arguments ...ast.Expr) (TypeResult, error) {

	alias, parameters := declaredType{}, []string{}
	if ident, ok := ast.Unparen(generic).(*ast.Ident); ok {
		if declaration, found := r.declared[ident.Name]; found && declaration.spec.Assign.IsValid() {
			alias, parameters = declaration, typeParamNames(declaration.spec.TypeParams)
		}
	}
	if len(parameters) != len(arguments) || slices.Contains(r.open, alias.spec) {
		format := "%s[" + strings.Repeat("%s, ", len(arguments)-1) + "%s]"
		return r.compose(format, slices.Concat([]ast.Expr{generic}, arguments)...)
	}

	reader := r.at(alias)
	for i, argument := range arguments {
		resolved, err := r.read(argument)
		if err != nil {
			return TypeResult{}, err
		}
		reader.generic[parameters[i]] = resolved
	}
	return reader.read(alias.spec.Type)
}

// named resolves a name without a package before it.
//
// Parameters:
//   - `ident`: the name.
//
// Returns:
//   - `TypeResult`: a type parameter, a type of the package with what it consists of, one of Go's, or an imported one.
//   - `error`: a type that can't be resolved.
func (r typeReader) named(ident *ast.Ident) (TypeResult, error) {

	if meaning, found := r.generic[ident.Name]; found {
		return meaning, nil
	}
	result := TypeResult{Name: ident.Name, Parts: []string{ident.Name}}
	declaration, found := r.declared[ident.Name]
	if !found && types.Universe.Lookup(ident.Name) == nil {
		return r.undeclared(ident)
	}
	if !found || slices.Contains(r.open, declaration.spec) {
		return result, nil
	}

	meaning, err := r.at(declaration).read(declaration.spec.Type)
	if err != nil || declaration.spec.Assign.IsValid() { // An alias is the type that it stands for.
		return meaning, err
	}
	result.Parts = append(result.Parts, meaning.Parts...)
	return result, nil
}

// owner finds the type that a function is a method of.
//
// Parameters:
//   - `function`: its declaration.
//
// Returns:
//   - `string`: the type's name, or "" for a function that is no method.
//   - `error`: a type that can't be resolved, or one that the package doesn't declare.
func (r typeReader) owner(function *ast.FuncDecl) (string, error) {

	if function.Recv == nil || len(function.Recv.List) == 0 {
		return "", nil
	}
	receiver, err := r.read(function.Recv.List[0].Type)
	if err != nil {
		return "", err
	}

	name, _, _ := strings.Cut(strings.TrimPrefix(receiver.Name, "*"), "[")
	if _, found := r.declared[name]; !found {
		return "", fmt.Errorf("%s: %s is a method of %s, which the package doesn't declare",
			r.source.fset.Position(function.Pos()), function.Name.Name, receiver.Name)
	}
	return name, nil
}

// params resolves a list of parameters or results.
//
// Parameters:
//   - `list`: the list, or nil for none.
//
// Returns:
//   - `[]ParamResult`: one entry for each name, or for a type without a name.
//   - `error`: a type that can't be resolved.
func (r typeReader) params(list *ast.FieldList) ([]ParamResult, error) {

	if list == nil {
		return nil, nil
	}

	var result []ParamResult
	for _, field := range list.List {
		resolved, err := r.read(field.Type)
		if err != nil {
			return nil, err
		}
		_, variadic := field.Type.(*ast.Ellipsis)
		param := ParamResult{Type: resolved, Variadic: variadic}
		if len(field.Names) == 0 {
			result = append(result, param)
		}
		for _, name := range field.Names {
			param.Name, param.ScriptName = name.Name, op.CamelToSnake(name.Name)
			result = append(result, param)
		}
	}
	return result, nil
}

// read resolves a type.
//
// A pointer, a list, a map or a channel is made of what it holds, and a struct or an interface of what it embeds. A
// struct's other fields don't count, because a caller can leave them out. A function's parameters and results don't
// either.
//
// Parameters:
//   - `expr`: the type, as the file spells it.
//
// Returns:
//   - `TypeResult`: the type that it stands for.
//   - `error`: a package that no import explains, or an expression that is no type.
func (r typeReader) read(expr ast.Expr) (TypeResult, error) {

	switch t := ast.Unparen(expr).(type) {
	case *ast.ArrayType:
		return r.compose("[]%s", t.Elt)
	case *ast.BinaryExpr: // Only an interface that is a constraint has these two.
		return r.compose("%s | %s", t.X, t.Y)
	case *ast.UnaryExpr:
		return r.compose("~%s", t.X)
	case *ast.ChanType:
		return r.compose("chan %s", t.Value)
	case *ast.Ellipsis:
		return r.compose("[]%s", t.Elt)
	case *ast.FuncType:
		return TypeResult{Name: types.ExprString(t), Parts: []string{}}, nil
	case *ast.Ident:
		return r.named(t)
	case *ast.IndexExpr:
		return r.instance(t.X, t.Index)
	case *ast.IndexListExpr:
		return r.instance(t.X, t.Indices...)
	case *ast.InterfaceType:
		return r.unnamed(t, t.Methods)
	case *ast.MapType:
		return r.compose("map[%s]%s", t.Key, t.Value)
	case *ast.SelectorExpr:
		return r.imported(t)
	case *ast.StarExpr:
		return r.compose("*%s", t.X)
	case *ast.StructType:
		return r.unnamed(t, t.Fields)
	default:
		return TypeResult{}, fmt.Errorf("%s: %s is no type",
			r.source.fset.Position(expr.Pos()), types.ExprString(expr))
	}
}

// typeParams resolves the constraints of type parameters.
//
// Parameters:
//   - `list`: the type parameters, or nil for none.
//
// Returns:
//   - `[]TypeParamDetail`: each type parameter, with the types that it can stand for.
//   - `error`: a type that can't be resolved.
func (r typeReader) typeParams(list *ast.FieldList) ([]TypeParamDetail, error) {

	if list == nil {
		return nil, nil
	}

	var result []TypeParamDetail
	for _, field := range list.List {
		allowed, err := r.allowed(field.Type)
		if err != nil {
			return nil, err
		}
		for _, name := range field.Names {
			result = append(result, TypeParamDetail{Name: name.Name, Constraint: allowed})
		}
	}
	return result, nil
}

// undeclared resolves a name that neither the package nor Go declares.
//
// Parameters:
//   - `ident`: the name.
//
// Returns:
//   - `TypeResult`: a type of the package that the file imports with a dot, or the name alone when there is none.
//   - `error`: more than one import with a dot, because any of them can have the type.
func (r typeReader) undeclared(ident *ast.Ident) (TypeResult, error) {

	paths := importsByName(r.source.node)["."]
	name := ident.Name
	switch len(paths) {
	case 0: // Go's compiler reports it.
	case 1:
		name = paths[0] + "." + name
	default:
		return TypeResult{}, fmt.Errorf("%s: %s can be from %s: import at most one of them with a dot",
			r.source.fset.Position(ident.Pos()), name, strings.Join(paths, " or "))
	}
	return TypeResult{Name: name, Parts: []string{name}}, nil
}

// unnamed resolves a struct or an interface that stands where a name could.
//
// Parameters:
//   - `expr`: the struct or the interface.
//   - `members`: its fields, or its methods.
//
// Returns:
//   - `TypeResult`: the type as the file spells it, with the parts of what it embeds.
//   - `error`: an embedded type that can't be resolved.
func (r typeReader) unnamed(expr ast.Expr, members *ast.FieldList) (TypeResult, error) {

	embedded, err := r.embedded(members)
	if err != nil {
		return TypeResult{}, err
	}

	parts := []string{}
	for _, inner := range embedded {
		parts = append(parts, inner.Parts...)
	}
	return TypeResult{Name: types.ExprString(expr), Parts: parts}, nil
}

// Actions

// at returns the reader for what a declaration says, which another file can spell in its own way.
//
// Parameters:
//   - `declaration`: the declaration of a type of the package.
//
// Returns:
//   - `typeReader`: the reader.
func (r typeReader) at(declaration declaredType) typeReader {

	return typeReader{
		source:   declaration.source,
		declared: r.declared,
		generic:  themselves(typeParamNames(declaration.spec.TypeParams)),
		open:     slices.Concat(r.open, []*ast.TypeSpec{declaration.spec}),
	}
}

// constraint finds the declaration that tells which types a name in a constraint allows.
//
// Parameters:
//   - `name`: the name.
//
// Returns:
//   - `declaredType`: an interface of the package, or an alias, which can stand for one.
//   - `bool`: false for any other type, which allows itself alone.
func (r typeReader) constraint(name string) (declaredType, bool) {

	declaration, found := r.declared[name]
	if !found || slices.Contains(r.open, declaration.spec) {
		return declaredType{}, false
	}
	_, isInterface := ast.Unparen(declaration.spec.Type).(*ast.InterfaceType)
	return declaration, isInterface || declaration.spec.Assign.IsValid()
}

// endregion

// endregion

// endregion

// region HELPER FUNCTIONS

// assumedName tells what a file calls a package that it imports without giving it a name.
//
// goimports writes the name before the path of every other package, so the path is enough.
//
// Parameters:
//   - `importPath`: the package's import path.
//
// Returns:
//   - `string`: the path's last element that is no version, without go- before it and what no name can have after it.
func assumedName(importPath string) string {

	elements := strings.Split(importPath, "/")
	name := elements[len(elements)-1]
	if version, found := strings.CutPrefix(name, "v"); found && len(elements) > 1 {
		if _, err := strconv.Atoi(version); err == nil {
			name = elements[len(elements)-2]
		}
	}

	name = strings.TrimPrefix(name, "go-")
	end := strings.IndexFunc(name, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if end >= 0 {
		name = name[:end]
	}
	return name
}

// byName finds the declaration of each type.
//
// Parameters:
//   - `declarations`: the declarations of a package's types.
//
// Returns:
//   - `map[string]declaredType`: the declarations, by the names of the types.
//   - `error`: a type that is declared twice, with both places.
func byName(declarations []declaredType) (map[string]declaredType, error) {

	declared := make(map[string]declaredType, len(declarations))
	for _, declaration := range declarations {
		name := declaration.spec.Name.Name
		if other, found := declared[name]; found {
			return nil, fmt.Errorf("%s: %s is declared twice, the first time at %s",
				declaration.place(), name, other.place())
		}
		declared[name] = declaration
	}
	return declared, nil
}

// functionsIn describes the functions of a package.
//
// Parameters:
//   - `sources`: the package's files.
//   - `declared`: the types that it declares, by name.
//
// Returns:
//   - `map[string][]FunctionResult`: the methods, by the names of their types. "" has the other functions.
//   - `error`: a type that can't be resolved, or a method of a type that the package doesn't declare.
func functionsIn(sources []*parsedFile, declared map[string]declaredType) (map[string][]FunctionResult, error) {

	functions := map[string][]FunctionResult{}
	for _, source := range sources {
		for _, declaration := range source.node.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok {
				continue
			}
			owner, described, err := typeReader{source: source, declared: declared}.function(function)
			if err != nil {
				return nil, err
			}
			functions[owner] = append(functions[owner], described)
		}
	}
	return functions, nil
}

// importsByName lists the packages that a file imports.
//
// Parameters:
//   - `file`: the file.
//
// Returns:
//   - `map[string][]string`: the import paths, by what the file calls the package. Several can have a dot for a name.
func importsByName(file *ast.File) map[string][]string {

	result := map[string][]string{}
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue // Go's parser takes no such path.
		}
		name := assumedName(importPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		result[name] = append(result[name], importPath)
	}
	return result
}

// themselves lets each type parameter stand for itself, as it does in the declaration that it belongs to.
//
// Parameters:
//   - `names`: the names of the type parameters.
//
// Returns:
//   - `map[string]TypeResult`: what each name stands for.
func themselves(names []string) map[string]TypeResult {

	result := map[string]TypeResult{}
	for _, name := range names {
		result[name] = TypeResult{Name: name, Parts: []string{name}}
	}
	return result
}

// typeArguments names what a receiver calls the type parameters of its type, as T in *View[T].
//
// Parameters:
//   - `receiver`: the receiver, or nil for a function that is no method.
//
// Returns:
//   - `[]string`: the names, or none when the type has no type parameters.
func typeArguments(receiver *ast.FieldList) []string {

	var names []string
	if receiver == nil {
		return names
	}
	ast.Inspect(receiver, func(node ast.Node) bool {
		switch t := node.(type) {
		case *ast.IndexExpr:
			names = append(names, types.ExprString(t.Index))
		case *ast.IndexListExpr:
			for _, index := range t.Indices {
				names = append(names, types.ExprString(index))
			}
		}
		return true
	})
	return names
}

// typeParamNames lists the names of type parameters.
//
// Parameters:
//   - `list`: the type parameters, or nil for none.
//
// Returns:
//   - `[]string`: their names.
func typeParamNames(list *ast.FieldList) []string {

	var names []string
	if list == nil {
		return names
	}
	for _, field := range list.List {
		for _, name := range field.Names {
			names = append(names, name.Name)
		}
	}
	return names
}

// typesIn lists the types that a file declares, those inside its functions left out.
//
// Parameters:
//   - `source`: the file.
//
// Returns:
//   - `[]declaredType`: the declarations, in order, without those that Go lets nobody use, because their name is _.
func typesIn(source *parsedFile) []declaredType {

	var declared []declaredType
	for _, declaration := range source.node.Decls {
		group, ok := declaration.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range group.Specs {
			if typeSpec, ok := spec.(*ast.TypeSpec); ok && typeSpec.Name.Name != "_" {
				declared = append(declared, declaredType{group: group, source: source, spec: typeSpec})
			}
		}
	}
	return declared
}

// valuesIn names the variables and constants that a file declares, those inside its functions left out.
//
// Parameters:
//   - `source`: the file.
//
// Returns:
//   - `[]string`: the names, in order.
func valuesIn(source *parsedFile) []string {

	var names []string
	for _, declaration := range source.node.Decls {
		group, ok := declaration.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range group.Specs {
			if valueSpec, ok := spec.(*ast.ValueSpec); ok {
				for _, name := range valueSpec.Names {
					names = append(names, name.Name)
				}
			}
		}
	}
	return names
}

// endregion
