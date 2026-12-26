// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// region EXPORTED METHODS

// region Behaviors

// EmbeddedTypes returns the types that a struct embeds, resolved as [Provider.Signature] resolves them.
//
// Parameters:
//   - `path`: the folder of the struct's package.
//   - `name`: the struct's name.
//
// Returns:
//   - `[]TypeResult`: the types, in order, or none when the package has no such struct.
//   - `error`: what [Provider.Types] fails with, or a type that can't be resolved.
func (p *Provider) EmbeddedTypes(path, name string) ([]TypeResult, error) {

	declared, err := p.declaredTypes(path)
	if err != nil {
		return nil, fmt.Errorf("goast.embedded_types: %w", err)
	}

	result := []TypeResult{}
	for _, declaration := range declared {
		structType, ok := declaration.spec.Type.(*ast.StructType)
		if !ok || declaration.spec.Name.Name != name {
			continue
		}
		reader := typeReader{source: declaration.source, declared: declared}
		embedded, err := reader.embedded(structType.Fields)
		if err != nil {
			return nil, fmt.Errorf("goast.embedded_types: %w", err)
		}
		result = append(result, embedded...)
	}
	return result, nil
}

// Signature returns the types of a function's parameters and results, each as the type that its spelling stands for.
//
// A file can import a package by another name, and a package can give a type an alias. So two files can spell one type
// in two ways, and two types in the same way.
//
// Parameters:
//   - `path`: the file that declares the function.
//   - `name`: the function's name, with its type before it for a method, as in Graph.Run.
//
// Returns:
//   - `SignatureResult`: its types.
//   - `error`: what [Provider.Types] fails with, a file without such a function, or a type that can't be resolved.
func (p *Provider) Signature(path, name string) (SignatureResult, error) {

	source, err := p.parsedEntry(path)
	if err != nil {
		return SignatureResult{}, fmt.Errorf("goast.signature: %w", err)
	}
	declared, err := p.declaredTypes(filepath.Dir(path))
	if err != nil {
		return SignatureResult{}, fmt.Errorf("goast.signature: %w", err)
	}

	for _, declaration := range source.node.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || functionName(function) != strings.TrimPrefix(name, "*") {
			continue
		}
		reader := typeReader{source: source, declared: declared}
		params, err := reader.fields(function.Type.Params)
		if err != nil {
			return SignatureResult{}, fmt.Errorf("goast.signature: %w", err)
		}
		results, err := reader.fields(function.Type.Results)
		if err != nil {
			return SignatureResult{}, fmt.Errorf("goast.signature: %w", err)
		}
		return SignatureResult{Params: params, Results: results}, nil
	}
	return SignatureResult{}, fmt.Errorf("goast.signature: %s has no function %s", path, name)
}

// Types returns the types that a package declares, without those of its tests.
//
// It reads the package's own folder, and leaves out the folders in it, which hold other packages. A syntax error ends
// it, because the types of that file would look deleted. Only a generated file, *.gen.go, may have one: its program
// writes it again.
//
// Parameters:
//   - `path`: the package's folder.
//
// Returns:
//   - `[]TypeDeclarationResult`: the declarations. A type can have several, such as one for each system.
//   - `error`: a folder or a file that can't be read, or a syntax error.
func (p *Provider) Types(path string) ([]TypeDeclarationResult, error) {

	declared, err := p.declaredTypes(path)
	if err != nil {
		return nil, fmt.Errorf("goast.types: %w", err)
	}

	result := make([]TypeDeclarationResult, 0, len(declared))
	for _, declaration := range declared {
		doc := commentGroupRaw(typeSpecDoc(declaration.spec, declaration.group))
		result = append(result, TypeDeclarationResult{Name: declaration.spec.Name.Name, Doc: doc})
	}
	return result, nil
}

// endregion

// endregion

// region UNEXPORTED METHODS

// region Behaviors

// declaredTypes finds the types that [Provider.Types] lists.
//
// Parameters:
//   - `folder`: the package's folder.
//
// Returns:
//   - `[]declaredType`: the declarations, file by file.
//   - `error`: a folder or a file that can't be read, or a syntax error in a file that no program generates.
func (p *Provider) declaredTypes(folder string) ([]declaredType, error) {

	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}

	var declared []declaredType
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := p.parsedEntry(filepath.Join(folder, name))
		if err != nil {
			if strings.HasSuffix(name, ".gen.go") {
				continue // Its program writes it again, and that can be the one that asks.
			}
			return nil, err
		}
		declared = append(declared, typesIn(source)...)
	}
	return declared, nil
}

// endregion

// endregion

// region SUPPORTING TYPES

// SignatureResult holds the types of a function's parameters and results.
type SignatureResult struct {
	Params  []TypeResult `starlark:"params"`  // the parameters' types, one for each name, in order
	Results []TypeResult `starlark:"results"` // the results' types, likewise
}

// TypeDeclarationResult describes a type that a package declares.
type TypeDeclarationResult struct {
	Name string `starlark:"name"` // the type's name
	Doc  string `starlark:"doc"`  // the comment that documents it, without slashes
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

// typeReader resolves the types that one Go file spells.
//
// It knows the types that the file's own package declares, and only the names of the others.
type typeReader struct {
	source   *parsedFile     // the file
	declared []declaredType  // the types that the file's folder declares
	open     []*ast.TypeSpec // the declarations that led here, so that a type in itself has an end
}

// region UNEXPORTED METHODS

// region Behaviors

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

// fields resolves the types of a list of parameters or results.
//
// Parameters:
//   - `list`: the list, or nil for none.
//
// Returns:
//   - `[]TypeResult`: one type for each name, or for a type without a name.
//   - `error`: a type that can't be resolved.
func (r typeReader) fields(list *ast.FieldList) ([]TypeResult, error) {

	result := []TypeResult{}
	if list == nil {
		return result, nil
	}

	for _, field := range list.List {
		resolved, err := r.read(field.Type)
		if err != nil {
			return nil, err
		}
		for range max(1, len(field.Names)) {
			result = append(result, resolved)
		}
	}
	return result, nil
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

// named resolves a name without a package before it.
//
// Parameters:
//   - `ident`: the name.
//
// Returns:
//   - `TypeResult`: a type of the package itself with what it consists of, one that Go declares, or an imported one.
//   - `error`: a type that can't be resolved.
func (r typeReader) named(ident *ast.Ident) (TypeResult, error) {

	declarations := slices.DeleteFunc(slices.Clone(r.declared), func(declaration declaredType) bool {
		return declaration.spec.Name.Name != ident.Name ||
			declaration.source.node.Name.Name != r.source.node.Name.Name // It is in another package's file.
	})
	if len(declarations) == 0 && types.Universe.Lookup(ident.Name) == nil {
		return r.undeclared(ident)
	}

	result := TypeResult{Name: ident.Name, Parts: []string{ident.Name}}
	for _, declaration := range declarations {
		if slices.Contains(r.open, declaration.spec) {
			continue
		}
		reader := typeReader{
			source:   declaration.source,
			declared: r.declared,
			open:     slices.Concat(r.open, []*ast.TypeSpec{declaration.spec}),
		}
		meaning, err := reader.read(declaration.spec.Type)
		if err != nil {
			return TypeResult{}, err
		}
		if declaration.spec.Assign.IsValid() { // It is an alias.
			result.Name = meaning.Name
		}
		result.Parts = append(result.Parts, meaning.Parts...)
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

	switch t := expr.(type) {
	case *ast.ArrayType:
		return r.compose("[]%s", t.Elt)
	case *ast.ChanType:
		return r.compose("chan %s", t.Value)
	case *ast.Ellipsis:
		return r.compose("[]%s", t.Elt)
	case *ast.FuncType:
		return TypeResult{Name: types.ExprString(t), Parts: []string{}}, nil
	case *ast.Ident:
		return r.named(t)
	case *ast.IndexExpr:
		return r.compose("%s[%s]", t.X, t.Index)
	case *ast.IndexListExpr:
		format := "%s[" + strings.Repeat("%s, ", len(t.Indices)-1) + "%s]"
		return r.compose(format, slices.Concat([]ast.Expr{t.X}, t.Indices)...)
	case *ast.InterfaceType:
		return r.unnamed(t, t.Methods)
	case *ast.MapType:
		return r.compose("map[%s]%s", t.Key, t.Value)
	case *ast.ParenExpr:
		return r.read(t.X)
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

// functionName returns the name of a function in its file.
//
// Parameters:
//   - `function`: the function's declaration.
//
// Returns:
//   - `string`: its name, with its type before it for a method, as in Graph.Run.
func functionName(function *ast.FuncDecl) string {

	if function.Recv == nil || len(function.Recv.List) == 0 {
		return function.Name.Name
	}
	return strings.TrimPrefix(receiverTypeName(function.Recv.List[0].Type), "*") + "." + function.Name.Name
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

// typesIn lists the types that a file declares, those inside its functions left out.
//
// Parameters:
//   - `source`: the file.
//
// Returns:
//   - `[]declaredType`: the declarations, in order.
func typesIn(source *parsedFile) []declaredType {

	var declared []declaredType
	for _, declaration := range source.node.Decls {
		group, ok := declaration.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range group.Specs {
			if typeSpec, ok := spec.(*ast.TypeSpec); ok {
				declared = append(declared, declaredType{group: group, source: source, spec: typeSpec})
			}
		}
	}
	return declared
}

// endregion
