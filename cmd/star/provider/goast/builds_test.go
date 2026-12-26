// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// region HELPER FUNCTIONS

// buildOf writes a package, and reads its only build.
//
// Parameters:
//   - `t`: the test, which ends when the package has mistakes, or files for one system alone.
//   - `files`: the text of each file, by its path in the package's folder.
//
// Returns:
//   - `BuildResult`: what the package declares.
func buildOf(t *testing.T, files map[string]string) BuildResult {

	t.Helper()

	builds, err := newTestProvider().Builds(writePackage(t, files), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(builds) != 1 {
		t.Fatalf("the package has %d builds, want one", len(builds))
	}
	return builds[0]
}

// describeFunctions writes functions in short.
//
// Parameters:
//   - `functions`: the functions.
//
// Returns:
//   - `[]string`: a line for each one, as in `Read[T string|int](name string, more ...[]bool) int, error`.
func describeFunctions(functions []FunctionResult) []string {

	var lines []string
	for i := range functions {
		function := &functions[i]
		var params, results []string
		for _, param := range function.Params {
			dots := ""
			if param.Variadic {
				dots = "..."
			}
			params = append(params, param.Name+" "+dots+param.Type.Name)
		}
		for _, result := range function.Results {
			results = append(results, result.Name)
		}
		lines = append(lines, fmt.Sprintf("%s%s(%s) %s", function.Name, describeTypeParams(function.TypeParams),
			strings.Join(params, ", "), strings.Join(results, ", ")))
	}
	return lines
}

// describeTypeParams writes type parameters in short.
//
// Parameters:
//   - `typeParams`: the type parameters.
//
// Returns:
//   - `string`: the list in brackets, as in `[K string, V int|bool]`, or "" when there are none.
func describeTypeParams(typeParams []TypeParamDetail) string {

	var list []string
	for _, typeParam := range typeParams {
		list = append(list, typeParam.Name+" "+strings.Join(typeParam.Constraint, "|"))
	}
	if len(list) == 0 {
		return ""
	}
	return "[" + strings.Join(list, ", ") + "]"
}

// describeTypes writes types in short.
//
// Parameters:
//   - `declared`: the types.
//
// Returns:
//   - `[]string`: a line for each one, with an alias's meaning, what a struct embeds, and the names of the methods.
func describeTypes(declared []DeclarationResult) []string {

	var lines []string
	for i := range declared {
		declaration := &declared[i]
		line := declaration.Name + describeTypeParams(declaration.TypeParams)
		if declaration.Alias != "" {
			line += " = " + declaration.Alias
		}
		for _, embedded := range declaration.Embedded {
			line += " embeds " + embedded.Name
		}
		for j := range declaration.Methods {
			line += " ." + declaration.Methods[j].Name
		}
		lines = append(lines, line)
	}
	return lines
}

// writePackage writes files into a folder of their own.
//
// Parameters:
//   - `t`: the test, which ends when a file can't be written.
//   - `files`: the text of each file, by its path in the folder.
//
// Returns:
//   - `string`: the folder.
func writePackage(t *testing.T, files map[string]string) string {

	t.Helper()

	folder := t.TempDir()
	for name, text := range files {
		path := filepath.Join(folder, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

// endregion

// --- Builds ---

// TestBuilds_DescribesEachFunction proves that parameters and results come one by one, whatever shares its type.
//
// In a generic function, a type parameter hides a type of the package.
func TestBuilds_DescribesEachFunction(t *testing.T) {

	build := buildOf(t, map[string]string{"sample.go": `package sample

import "go.starlark.net/starlark"

// Read has a comment.
//
// It has two paragraphs.
func Read(a, b string, _ int, more ...bool) (first, second int, err error) { return }

// This comment belongs to nothing.

func Nothing() {}

func unnamed(string, ...int) (*int, error) { return nil, nil }

type Text interface{ ~string | ~[]byte }

type Any = interface{ Text | *starlark.Function }

type V = string

func Generic[K comparable, V Any | int, W interface { Text; String() string }](key K, value map[K]V) W { panic("") }
`})

	want := []string{
		"Read(a string, b string, _ int, more ...[]bool) int, int, error",
		"Nothing() ",
		"unnamed( string,  ...[]int) *int, error",
		"Generic[K comparable, V ~string|~[]byte|*go.starlark.net/starlark.Function|int, W ~string|~[]byte]" +
			"(key K, value map[K]V) W",
	}
	if got := describeFunctions(build.Functions); !slices.Equal(got, want) {
		t.Errorf("the functions are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	docs := []string{build.Functions[0].Doc, build.Functions[1].Doc}
	if want := []string{"Read has a comment.\n\nIt has two paragraphs.", ""}; !slices.Equal(docs, want) {
		t.Errorf("the first two comments are %q, want %q", docs, want)
	}
}

// TestBuilds_DescribesEachType proves that the types come in order, each with its own comment and what it embeds.
//
// In a generic type, a type parameter hides a type of the package.
func TestBuilds_DescribesEachType(t *testing.T) {

	build := buildOf(t, map[string]string{
		"names.go": "package sample\n\nimport \"example.com/module/pkg/op\"\n\ntype Base = op.ProviderBase\n",
		"sample.go": `package sample

import framework "example.com/module/pkg/op"

// Provider is one.
//
// +devlore:surface=script
type Provider struct {
	framework.ProviderBase
	*Base
	name string
}

// The sizes.
type (
	Size int

	// Width has a comment of its own.
	Width = Size

	Pair[K comparable, V int | string] struct{ Map[K, V] }

	Map[K comparable, V any] map[K]V

	K = string

	_ struct{ framework.ProviderBase }
)

func local() { type hidden struct{} }
`,
	})

	want := []string{
		"Base = example.com/module/pkg/op.ProviderBase",
		"Provider embeds example.com/module/pkg/op.ProviderBase embeds *example.com/module/pkg/op.ProviderBase",
		"Size",
		"Width = Size",
		"Pair[K comparable, V int|string] embeds Map[K, V]",
		"Map[K comparable, V any]",
		"K = string",
	}
	if got := describeTypes(build.Types); !slices.Equal(got, want) {
		t.Errorf("the types are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	var docs []string
	for _, declaration := range build.Types[1:4] {
		docs = append(docs, declaration.Doc)
	}
	wantDocs := []string{
		"Provider is one.\n\n+devlore:surface=script", "The sizes.", "Width has a comment of its own.",
	}
	if !slices.Equal(docs, wantDocs) {
		t.Errorf("the comments are %q, want %q", docs, wantDocs)
	}
}

// TestBuilds_FindsMethodsOfEachType proves that a method belongs to a type, however its receiver spells that type.
//
// The names that a receiver gives to type parameters hide types of the package.
func TestBuilds_FindsMethodsOfEachType(t *testing.T) {

	build := buildOf(t, map[string]string{
		"aliases.go": "package sample\n\ntype (\n\tFirst = Second\n\tSecond = (Provider)\n\tThird = *Provider\n)\n",
		"more.go":    "package sample\n\nfunc (p *Provider) FromAnotherFile() {}\n",
		"sample.go": `package sample

type Provider struct{}

func (p *Provider) ByPointer() {}

func (p Provider) ByValue() {}

func (*Provider) WithoutName() {}

func (p (*(Provider))) InParentheses() {}

func (p *First) ByAlias() {}

func (p Third) ByAliasOfPointer() {}

type View[K comparable, V any] struct{}

type Key = string

func (v *View[Key, _]) Get(key Key) (View[Key, string], error) { panic("") }

func (v View[K, V]) Map[W any](change func(V) W) *View[K, W] { return nil }
`,
	})

	want := []string{
		"First = Provider", "Second = Provider", "Third = *Provider",
		"Provider .FromAnotherFile .ByPointer .ByValue .WithoutName .InParentheses .ByAlias .ByAliasOfPointer",
		"View[K comparable, V any] .Get .Map", "Key = string",
	}
	if got := describeTypes(build.Types); !slices.Equal(got, want) {
		t.Errorf("the types are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	want = []string{"Get(key Key) View[Key, string], error", "Map[W any](change func(V) W) *View[K, W]"}
	if got := describeFunctions(build.Types[4].Methods); !slices.Equal(got, want) {
		t.Errorf("the methods of View are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(build.Functions) > 0 {
		t.Errorf("the methods are functions too: %v", describeFunctions(build.Functions))
	}
}

// TestBuilds_NamesEachValue proves that Builds names the package's variables and constants, but none of a function's.
func TestBuilds_NamesEachValue(t *testing.T) {

	build := buildOf(t, map[string]string{
		"more.go": "package sample\n\nconst (\n\tFirst, second = iota, \"\"\n\tThird, _\n)\n",
		"sample.go": `package sample

var Table = map[string]int{}

var (
	left, Right int
	err         error
)

func Local() int {
	const inner = 1
	var other = 2
	return inner + other
}
`,
	})

	want := []string{"First", "second", "Third", "_", "Table", "left", "Right", "err"}
	if !slices.Equal(build.Values, want) {
		t.Errorf("the values are %q, want %q", build.Values, want)
	}
}

// TestBuilds_ReadsEachSystem proves that a package with files for one system has a build for each set of files.
func TestBuilds_ReadsEachSystem(t *testing.T) {

	builds, err := newTestProvider().Builds(writePackage(t, map[string]string{
		"code_unix.go":    "//go:build unix\n\npackage sample\n\nimport \"context\"\n\ntype Code = context.Context\n",
		"code_windows.go": "package sample\n\ntype Code = string\n\nfunc OnlyThere() {}\n",
		"sample.go":       "package sample\n\nfunc Read(code Code) {}\n",
	}), nil)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, build := range builds {
		got = append(got, strings.Join(build.Systems, " ")+": "+strings.Join(describeFunctions(build.Functions), ""))
	}
	want := []string{
		"darwin/amd64 darwin/arm64 linux/amd64 linux/arm64: Read(code context.Context) ",
		"windows/amd64 windows/arm64: OnlyThere() Read(code string) ",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the builds are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestBuilds_ReadsPackageAlone proves that no other file has a say, not even one with a mistake in it.
func TestBuilds_ReadsPackageAlone(t *testing.T) {

	const broken = "\n\ntype Provider struct\n"
	provider := newTestProvider()
	folder := writePackage(t, map[string]string{
		"broken.gen.go":   "package sample" + broken,
		"child/child.go":  "package child" + broken,
		"sample.go":       "package sample\n\ntype Provider struct{}\n",
		"sample_test.go":  "package sample" + broken,
		"tool.go":         "//go:build ignore\n\npackage main" + broken,
		"without_code.go": "",
	})

	builds, err := provider.Builds(folder, []string{"broken.gen.go", "without_code.go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(builds) != 1 || builds[0].Name != "sample" ||
		!slices.Equal(describeTypes(builds[0].Types), []string{"Provider"}) {
		t.Errorf("the builds are %+v, want one of the package sample with the type Provider", builds)
	}

	for _, leaveOut := range []string{"broken.gen.go", "without_code.go"} {
		if builds, err := provider.Builds(folder, []string{leaveOut}); err == nil {
			t.Errorf("without %s alone, the builds are %+v, want an error", leaveOut, builds)
		}
	}
}

// TestBuilds_RefusesMistake proves that Builds names the place of a mistake, and returns no part of a package.
func TestBuilds_RefusesMistake(t *testing.T) {

	const sample = "package sample\n\n"
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"syntax error": {map[string]string{"sample.go": sample + "type Size struct\n"}, "sample.go:3:18: "},
		"syntax error on Windows": {
			map[string]string{"sample.go": sample, "size_windows.go": sample + "type Size struct\n"},
			"goast.builds: for windows/amd64, windows/arm64: ",
		},
		"two types with one name": {
			map[string]string{"a.go": sample + "type Size int\n", "b.go": sample + "type Size string\n"},
			"b.go:3:6: Size is declared twice, the first time at ",
		},
		"method of no type": {
			map[string]string{"sample.go": sample + "func (p *Provider) Read() {}\n"},
			"sample.go:3:1: Read is a method of *Provider, which the package doesn't declare",
		},
		"method of another package's type": {
			map[string]string{
				"sample.go": sample + "import \"os\"\n\ntype File = os.File\n\nfunc (f *File) Read() {}\n",
			},
			"sample.go:7:1: Read is a method of *os.File, which the package doesn't declare",
		},
		"two programs": {
			map[string]string{"sample.go": sample, "tool.go": "package main\n"},
			"found packages sample (sample.go) and main",
		},
		"unknown import": {
			map[string]string{
				"sample.go": sample + "import \"example.com/ctx\"\n\nfunc Read(ctx context.Context) {}\n",
			},
			"sample.go:5:15: no import is called context",
		},
		"two imports with one name": {
			map[string]string{
				"sample.go": sample + "import (\n\t\"example.com/go-context\"\n\t\"context\"\n)\n\n" +
					"func Read(ctx context.Context) {}\n",
			},
			"sample.go:8:15: context can be example.com/go-context or context",
		},
		"two imports with a dot": {
			map[string]string{
				"sample.go": sample + "import (\n\t. \"context\"\n\t. \"example.com/context\"\n)\n\n" +
					"func Read(ctx Context) {}\n",
			},
			"sample.go:8:15: Context can be from context or example.com/context",
		},
	} {
		builds, err := newTestProvider().Builds(writePackage(t, c.files), nil)
		if err == nil || !strings.Contains(err.Error(), c.want) || builds != nil {
			t.Errorf("%s: Builds returned %+v with the error %v, want an error with %q", name, builds, err, c.want)
		}
	}

	missing := filepath.Join(t.TempDir(), "missing")
	if builds, err := newTestProvider().Builds(missing, nil); err == nil {
		t.Errorf("a missing folder has the builds %+v, want an error", builds)
	}
}

// TestBuilds_ResolvesWhatSpellingHides proves that Builds reads Go as its compiler does, and not as text.
func TestBuilds_ResolvesWhatSpellingHides(t *testing.T) {

	const op = "example.com/module/pkg/op"
	cases := []struct {
		name     string
		imports  string            // the import block's lines
		declared string            // more declarations of the file
		others   map[string]string // the package's other files
		spelling string            // the parameter's type
		want     string            // the type's name
		parts    []string          // its parts
	}{
		{name: "Go's own type", spelling: "string", want: "string", parts: []string{"string"}},
		{
			name: "import", imports: `"context"`, spelling: "context.Context",
			want: "context.Context", parts: []string{"context.Context"},
		},
		{
			name: "renamed import", imports: `stdctx "context"`, spelling: "stdctx.Context",
			want: "context.Context", parts: []string{"context.Context"},
		},
		{
			name: "import with a dot", imports: `. "context"`, spelling: "Context",
			want: "context.Context", parts: []string{"context.Context"},
		},
		{
			name: "another package with the same name", imports: `"example.com/context"`,
			spelling: "context.Context",
			want:     "example.com/context.Context", parts: []string{"example.com/context.Context"},
		},
		{
			name: "import with a version", imports: `"example.com/go-graph/v2"`, spelling: "graph.Node",
			want: "example.com/go-graph/v2.Node", parts: []string{"example.com/go-graph/v2.Node"},
		},
		{
			name: "import with a version after a dot", imports: `"example.com/yaml.v3"`, spelling: "yaml.Node",
			want: "example.com/yaml.v3.Node", parts: []string{"example.com/yaml.v3.Node"},
		},
		{
			name: "pointer", imports: `framework "` + op + `"`, spelling: "*framework.ActivationRecord",
			want: "*" + op + ".ActivationRecord", parts: []string{op + ".ActivationRecord"},
		},
		{
			name: "parentheses", imports: `"context"`, spelling: "[](context.Context)",
			want: "[]context.Context", parts: []string{"context.Context"},
		},
		{
			name: "alias with a comment in it", imports: `"context"`,
			declared: "type Ctx = /* the standard one */ context.Context", spelling: "Ctx",
			want: "context.Context", parts: []string{"context.Context"},
		},
		{
			name: "alias over two lines", imports: `"context"`,
			declared: "type (\n\tCtx =\n\t\t(context.Context) // in parentheses\n)",
			spelling: "Ctx", want: "context.Context", parts: []string{"context.Context"},
		},
		{
			name: "declaration in a comment", imports: `"context"`,
			declared: "type Code string\n\n/*\ntype Code = context.Context\n*/\n\nvar _ context.Context",
			spelling: "Code", want: "Code", parts: []string{"Code", "string"},
		},
		{
			name:     "declaration in a string",
			declared: "type Code string\n\nconst example = `\ntype Code = context.Context\n`",
			spelling: "Code", want: "Code", parts: []string{"Code", "string"},
		},
		{
			name: "declaration in a function", imports: `"context"`,
			declared: "type Code string\n\nfunc local() {\n\ttype Code = context.Context\n\tvar _ Code\n}",
			spelling: "Code", want: "Code", parts: []string{"Code", "string"},
		},
		{
			name: "alias of an alias in a file with other imports", others: map[string]string{
				"first.go":  "package sample\n\ntype First = *Second\n",
				"second.go": "package sample\n\nimport stdctx \"context\"\n\ntype Second = stdctx.Context\n",
			},
			imports: `stdctx "example.com/context"`, declared: "var _ stdctx.Context", spelling: "First",
			want: "*context.Context", parts: []string{"context.Context"},
		},
		{
			name: "alias of a type of the package", imports: `"context"`,
			declared: "type Session struct{ context.Context }\n\ntype View = Session", spelling: "[]*View",
			want: "[]*Session", parts: []string{"Session", "context.Context"},
		},
		{
			name: "map key", imports: `"context"`, spelling: "map[context.Context]string",
			want: "map[context.Context]string", parts: []string{"context.Context", "string"},
		},
		{
			name: "containers in containers", imports: `"context"`,
			spelling: "map[string][2]map[int]<-chan []*context.Context",
			want:     "map[string][]map[int]chan []*context.Context",
			parts:    []string{"string", "int", "context.Context"},
		},
		{
			name: "defined type", imports: `"context"`, declared: "type Contexts []context.Context",
			spelling: "Contexts", want: "Contexts", parts: []string{"Contexts", "context.Context"},
		},
		{
			name: "recursive types", declared: "type Tree map[string]Leaf\n\ntype Leaf []Tree", spelling: "Tree",
			want: "Tree", parts: []string{"Tree", "string", "Leaf", "Tree"},
		},
		{
			name: "interface that embeds another", imports: `"context"`,
			declared: "type Session interface {\n\tcontext.Context\n\tClose(name string) error\n}",
			spelling: "Session", want: "Session", parts: []string{"Session", "context.Context"},
		},
		{
			name: "struct and function", imports: `"context"`,
			declared: "type Options struct {\n\tParent context.Context\n\tRun func(ctx context.Context)\n}",
			spelling: "map[string]Options", want: "map[string]Options", parts: []string{"string", "Options"},
		},
		{
			name: "struct that embeds another type", imports: `"context"`,
			declared: "type Options struct {\n\t*Base\n\tname string\n}\n\ntype Base struct{ context.Context }",
			spelling: "[]Options", want: "[]Options", parts: []string{"Options", "Base", "context.Context"},
		},
		{
			name: "types without a name", imports: `"context"`,
			spelling: "map[string]struct{ Run func(ctx context.Context) }",
			want:     "map[string]struct{Run func(ctx context.Context)}", parts: []string{"string"},
		},
		{
			name: "type called unknown", declared: "type unknown string", spelling: "[]unknown",
			want: "[]unknown", parts: []string{"unknown", "string"},
		},
		{
			name: "generic type", imports: `"context"`, declared: "type Pair[A, B any] struct{}",
			spelling: "Pair[string, context.Context]",
			want:     "Pair[string, context.Context]", parts: []string{"Pair", "string", "context.Context"},
		},
		{
			name: "generic alias", imports: `"context"`,
			declared: "type Table[K comparable, V any] = map[K][]Table2[V]\n\ntype Table2[K any] = *(K)",
			spelling: "Table[string, context.Context]",
			want:     "map[string][]*context.Context", parts: []string{"string", "context.Context"},
		},
		{
			name: "generic alias that needs no type", imports: `"context"`, declared: "type Named[T any] = string",
			spelling: "Named[context.Context]", want: "string", parts: []string{"string"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			files := map[string]string{"sample.go": "package sample\n\nimport (\n" + c.imports + "\n)\n\n" +
				c.declared + "\n\nfunc Read(value " + c.spelling + ") {}\n"}
			maps.Copy(files, c.others)
			functions := buildOf(t, files).Functions
			got := functions[len(functions)-1].Params[0].Type
			if got.Name != c.want || !slices.Equal(got.Parts, c.parts) {
				t.Errorf("%s is %s with the parts %v, want %s with %v",
					c.spelling, got.Name, got.Parts, c.want, c.parts)
			}
		})
	}
}

// TestBuilds_TellsHowNamesAreUsed proves that Go says which names it exports, and the engine what a script calls them.
//
// Both know letters of every alphabet, and the engine separates a word from a digit before it.
func TestBuilds_TellsHowNamesAreUsed(t *testing.T) {

	build := buildOf(t, map[string]string{"sample.go": `package sample

type Öffnung struct{}

func (ö *Öffnung) SHA256Sum(größe2Tief int) {}

func (ö *Öffnung) schließen() {}

type öffnung struct{}

func Read2Files(string) {}
`})

	var got []string
	for i := range build.Types {
		declared := &build.Types[i]
		got = append(got, fmt.Sprintf("%s %t %s", declared.Name, declared.Exported, declared.ScriptName))
	}
	functions := slices.Concat(build.Types[0].Methods, build.Functions)
	for i := range functions {
		function := &functions[i]
		got = append(got, fmt.Sprintf("%s %t %s", function.Name, function.Exported, function.ScriptName))
		for _, param := range function.Params {
			got = append(got, fmt.Sprintf("%q %q", param.Name, param.ScriptName))
		}
	}
	want := []string{
		"Öffnung true öffnung", "öffnung false öffnung",
		"SHA256Sum true sha256_sum", `"größe2Tief" "größe2_tief"`, "schließen false schließen",
		"Read2Files true read2_files", `"" ""`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("the names are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
