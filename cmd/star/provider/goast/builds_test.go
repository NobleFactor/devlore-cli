// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// samplePackages has the packages that a test's package can import: those of its module example.com, and of another.
//
// Go tells them from the paths alone neither by their names nor by what they declare.
var samplePackages = map[string]string{
	"context/context.go": "package context\n\ntype Context interface{ Value() string }\n",
	"formatwire/value.go": "package payload\n\nimport \"example.com/missing\"\n\ntype Value struct{}\n\n" +
		"func Local() { missing.Call() }\n",
	"go-graph/v2/node.go": "package graph\n\ntype Node struct{}\n",
	"module/pkg/op/op.go": "package op\n\ntype ActivationRecord struct{}\n\ntype ProviderBase struct{}\n\n" +
		"type Resource interface{ resourceBase() }\n\ntype ResourceBase struct{}\n\n" +
		"func (r *ResourceBase) resourceBase() {}\n",
	"names/names.go": "package names\n\nimport \"context\"\n\ntype Ctx = context.Context\n\n" +
		"type Session struct{ Ctx }\n\ntype View[T any] = []*T\n",
	"other/go.mod":          "module example.com/other\n\ngo 1.27\n",
	"other/code_unix.go":    "//go:build unix\n\npackage other\n\ntype Result = string\n",
	"other/code_windows.go": "package other\n\ntype Result = int\n",
	"starlark/value.go": "package starlark\n\ntype Function struct{}\n\ntype Value interface{ String() string }\n\n" +
		"type Callable interface {\n\tValue\n\tName() string\n}\n\ntype Number interface{ ~int | float64 }\n",
	"yaml.v3/node.go": "package yaml\n\ntype Node struct{}\n",
}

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

// writePackage writes the package example.com/sample, and the samplePackages beside it.
//
// Parameters:
//   - `t`: the test, which ends when a file can't be written.
//   - `files`: the text of each file, by its path in the package's folder.
//
// Returns:
//   - `string`: the package's folder.
func writePackage(t *testing.T, files map[string]string) string {

	t.Helper()

	module := t.TempDir()
	texts := maps.Clone(samplePackages)
	texts["go.mod"] = "module example.com\n\ngo 1.27\n\nrequire example.com/other v0.0.0\n\n" +
		"replace example.com/other => ./other\n"
	for name, text := range files {
		texts["sample/"+name] = text
	}
	for name, text := range texts {
		path := filepath.Join(module, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(module, "sample")
}

// endregion

// --- Builds ---

// TestBuilds_DescribesEachFunction proves that parameters and results come one by one, whatever shares its type.
//
// In a generic function, a type parameter hides a type of the package.
func TestBuilds_DescribesEachFunction(t *testing.T) {

	build := buildOf(t, map[string]string{"sample.go": `package sample

import "example.com/starlark"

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

func Constrained[A any, B starlark.Callable, C starlark.Number, D interface{ starlark.Value; Text }]() {}
`})

	want := []string{
		"Read(a string, b string, _ int, more ...[]bool) int, int, error",
		"Nothing() ",
		"unnamed( string,  ...[]int) *int, error",
		"Generic[K comparable, V ~string|~[]byte|*example.com/starlark.Function|int, W ~string|~[]byte]" +
			"(key K, value map[K]V) W",
		"Constrained[A any, B example.com/starlark.Callable, C ~int|float64, D ~string|~[]byte]() ",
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

	Another Provider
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
		"Another embeds example.com/module/pkg/op.ProviderBase embeds *example.com/module/pkg/op.ProviderBase",
	}
	if got := describeTypes(build.Types); !slices.Equal(got, want) {
		t.Errorf("the types are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if want := "example.com/sample"; build.ImportPath != want {
		t.Errorf("the import path is %q, want %q", build.ImportPath, want)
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

// TestBuilds_FindsContexts proves that a type counts as a context when it can serve as one, whatever its name is.
//
// What a caller can leave out of a value doesn't count, and neither does what a function would get later.
func TestBuilds_FindsContexts(t *testing.T) {

	const byHand = `

type Whole interface {
	Close() error
	Deadline() (deadline time.Time, ok bool)
	Done() <-chan struct{}
	Err() error
	Value(key any) any
}
`
	build := buildOf(t, map[string]string{"sample.go": `package sample

import (
	"context"
	"time"
)

type Input context.Context

type Another = Input

type Session struct{ Another }

type More interface {
	Input
	Close() error
}
` + byHand + `
type Call struct{}

func (c *Call) Deadline() (deadline time.Time, ok bool) { return }

func (c *Call) Done() <-chan struct{} { return nil }

func (c *Call) Err() error { return nil }

func (c *Call) Value(key any) any { return nil }

type Part interface {
	Done() <-chan struct{}
	Err() error
}

type Box[T any] struct{ value T }

type Options struct{ Parent Input }

func With(
	a Input, b Another, c *Input, d []Input, e [2]Input, f map[string]Input, g map[Input]string, h <-chan Input,
	i Session, j *Session, k More, l Whole, m *Call, n Box[Input], o struct{ Input }, p ...Input,
) {
}

func Without(a Part, b Call, c Options, d struct{ Parent Input }, e func(Input) Input, f Box[string], g any, h error) {}
`})
	for i, want := range []bool{true, false} {
		for _, param := range build.Functions[i].Params {
			if param.Type.Context != want {
				t.Errorf("the parameter %s of %s, with the type %s, counts as a context: %t, want %t",
					param.Name, build.Functions[i].Name, param.Type.Name, !want, want)
			}
		}
	}

	build = buildOf(t, map[string]string{
		"sample.go": "package sample\n\nimport \"time\"" + byHand + "\nfunc Read(value Whole) {}\n",
	})
	if !build.Functions[0].Params[0].Type.Context {
		t.Error("an interface with all methods of a context is none in a package that doesn't import context")
	}
}

// TestBuilds_FindsMethodsOfEachType proves that a method belongs to a type, however its receiver spells that type.
//
// The names that a receiver gives to type parameters hide types of the package.
func TestBuilds_FindsMethodsOfEachType(t *testing.T) {

	build := buildOf(t, map[string]string{
		"aliases.go": "package sample\n\ntype (\n\tFirst = Second\n\tSecond = (Provider)\n\tThird = *Provider\n)\n",
		"more.go":    "package sample\n\n// FromAnotherFile has a comment.\nfunc (p *Provider) FromAnotherFile() {}\n",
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
		t.Fatalf("the types are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got, want := build.Types[3].Methods[0].Doc, "FromAnotherFile has a comment."; got != want {
		t.Errorf("the first method has the comment %q, want %q", got, want)
	}

	want = []string{"Get(key Key) View[Key, string], error", "Map[W any](change func(V) W) *View[K, W]"}
	if got := describeFunctions(build.Types[4].Methods); !slices.Equal(got, want) {
		t.Errorf("the methods of View are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(build.Functions) > 0 {
		t.Errorf("the methods are functions too: %v", describeFunctions(build.Functions))
	}
}

// TestBuilds_FollowsImports proves that systems share a build only when what a package imports means the same there.
//
// Its declarations can rest on a file for Windows alone in the next package, or in the one after that.
func TestBuilds_FollowsImports(t *testing.T) {

	const variant, next = "example.com/sample/variant", "example.com/sample/next"
	const onUnix = "darwin/amd64 darwin/arm64 linux/amd64 linux/arm64"
	const onWindows = "windows/amd64 windows/arm64"
	apart, together := []string{onUnix, onWindows}, []string{onUnix + " " + onWindows}
	imported := func(importPath string) string { return `import "` + importPath + "\"\n\n" }

	cases := []struct {
		name     string
		all      string            // what the imported package declares on every system
		unix     string            // what it declares on macOS and Linux alone
		windows  string            // what it declares on Windows alone
		others   map[string]string // more files
		imports  string            // what the package imports, or "" for the imported package by its name
		spelling string            // the parameter's type, or "" for variant.Result
		want     []string          // the systems of each build
	}{
		// What a type stands for.
		{name: "alias", unix: "type Result = string", windows: "type Result = int", want: apart},
		{
			name: "alias of a type for each system", all: "type Result = []code",
			unix: "type code string", windows: "type code int", want: apart,
		},
		{
			name: "type that another one is defined by", all: "type Result code",
			unix: "type code string", windows: "type code int", want: apart,
		},
		{
			name: "type in a struct", all: "type Result struct{ code }",
			unix: "type code struct{}", windows: "type code interface{}", want: apart,
		},
		{
			name: "type for a type parameter", all: "type Result = list[code]\n\ntype list[T any] []T",
			unix: "type code string", windows: "type code int", want: apart,
		},
		{
			name: "type of another package", all: imported(next) + "type Result = next.Code",
			others: map[string]string{
				"next/a_unix.go":    "//go:build unix\n\npackage next\n\ntype Code string\n",
				"next/b_windows.go": "package next\n\ntype Code int\n",
			},
			want: apart,
		},
		{
			name: "type that a file imports with a dot", unix: "type Result = string", windows: "type Result = int",
			imports: `. "` + variant + `"`, spelling: "Result", want: apart,
		},
		{name: "type of another module", imports: `"example.com/other"`, spelling: "other.Result", want: apart},
		{
			name: "type for each processor", others: map[string]string{
				"variant/a_arm64.go": "package variant\n\ntype Result = string\n",
				"variant/b_amd64.go": "package variant\n\ntype Result = int\n",
			},
			want: []string{"darwin/amd64 linux/amd64 windows/amd64", "darwin/arm64 linux/arm64 windows/arm64"},
		},

		// What a type can do.
		{name: "method", all: "type Result struct{}", windows: "func (r *Result) Read() {}", want: apart},
		{
			name: "method that Windows lacks", all: "type Result struct{}", unix: "func (r *Result) Read() {}",
			want: apart,
		},
		{
			name: "method of a type in a struct", all: "type Result struct{ code }\n\ntype code struct{}",
			windows: "func (c code) Read() {}", want: apart,
		},
		{
			name: "method of a type with type parameters", all: "type Result = *list[string]\n\ntype list[T any] []T",
			windows: "func (l *(list[T])) Read() {}", want: apart,
		},
		{
			name: "method of an alias", all: "type Result struct{}\n\ntype code = *Result",
			windows: "func (c code) Read() {}", want: apart,
		},
		{
			name: "method of an alias for Windows alone", all: "type Result struct{}",
			windows: "type code = Result\n\nfunc (c *code) Read() {}", want: apart,
		},

		// What a value is.
		{
			name: "constant", all: "type Result [size]string", unix: "const size = 1", windows: "const size = 2",
			want: apart,
		},
		{
			name: "constant without a value of its own",
			all:  "type Result [second]string\n\nconst (\n\tfirst = iota + size\n\tsecond\n)",
			unix: "const size = 1", windows: "const size = 2", want: apart,
		},
		{
			name: "variable with the type of a function's result", all: "var Sizes = sizes()",
			unix: "func sizes() [1]int { panic(0) }", windows: "func sizes() [2]int { panic(0) }",
			spelling: "[len(variant.Sizes)]string", want: apart,
		},

		// Go's own names.
		{name: "type that hides Go's own", all: "type Result = []string", windows: "type string int", want: apart},
		{
			name:    "constant that hides Go's own",
			all:     "type Result [second]string\n\nconst (\n\tfirst = iota + 1\n\tsecond\n)",
			windows: "const iota = 5", want: apart,
		},

		// What makes no difference.
		{
			name: "other names", all: "type Result struct{}\n\ntype code struct{}", unix: "func help() {}",
			windows: "func help() {}\n\nfunc (c *code) Read() {}\n\nconst size = 1\n\ntype more struct{ Result }",
			want:    together,
		},
		{
			name: "what the body of a function needs",
			all:  "type Result struct{}\n\nfunc (r *Result) Read() { help() }",
			unix: "func help() {}", windows: "func help() { type string int }", want: together,
		},
		{
			name: "test", all: "type Result struct{}",
			others: map[string]string{
				"variant/code_windows_test.go": "package variant\n\ntype alias = Result\n\nfunc (a *alias) Read() {}\n",
			},
			want: together,
		},
		{name: "Go's own library", all: imported("os") + "type Result = os.File", want: together},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			t.Parallel()
			files := maps.Clone(c.others)
			if files == nil {
				files = map[string]string{}
			}
			for name, declared := range map[string]string{
				"all.go": c.all, "code_unix.go": c.unix, "code_windows.go": c.windows,
			} {
				header := "package variant\n\n"
				if name == "code_unix.go" {
					header = "//go:build unix\n\n" + header
				}
				if declared != "" {
					files["variant/"+name] = header + declared + "\n"
				}
			}
			files["sample.go"] = "package sample\n\nimport " + cmp.Or(c.imports, `"`+variant+`"`) +
				"\n\nfunc Read(value " + cmp.Or(c.spelling, "variant.Result") + ") {}\n"

			builds, err := newTestProvider().Builds(writePackage(t, files), nil)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for i := range builds {
				got = append(got, strings.Join(builds[i].Systems, " "))
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("the builds are for\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// TestBuilds_ListsImportsOfItsModule proves that a build names every folder that a change in the package can come from.
//
// It names those that the package needs through others, those for a body alone, and one that isn't there yet. Another
// module's packages change only with the version in go.mod. What an imported package needs on Linux alone counts once
// one of its names means something else there.
func TestBuilds_ListsImportsOfItsModule(t *testing.T) {

	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string // the folders of each build
	}{
		{"each way to need a package", map[string]string{
			"../root.go":           "package root\n",
			"child/child.go":       "package child\n\nimport _ \"example.com\"\n",
			"child/child_linux.go": "package child\n\nimport _ \"example.com/starlark\"\n",
			"sample.go": `package sample

import (
	"context"

	payload "example.com/formatwire"
	"example.com/names"
	_ "example.com/other"
	_ "example.com/sample/child"
)

func Read(ctx names.Ctx) context.Context { return payload.Local }
`,
		}, []string{". formatwire missing names sample/child"}},
		{"another meaning on Linux", map[string]string{
			"child/child_linux.go": "package child\n\nimport \"example.com/starlark\"\n\ntype Value = starlark.Value\n",
			"child/child_other.go": "//go:build !linux\n\npackage child\n\ntype Value = string\n",
			"sample.go": "package sample\n\nimport \"example.com/sample/child\"\n\n" +
				"func Read(value child.Value) {}\n",
		}, []string{"sample/child", "sample/child starlark"}},
	} {
		builds, err := newTestProvider().Builds(writePackage(t, c.files), nil)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, build := range builds {
			got = append(got, strings.Join(build.Imports, " "))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the folders of each build are %q, want %q", c.name, got, c.want)
		}
	}
}

// TestBuilds_NeedsOnlyDeclarations proves that what isn't there yet stops star only where a declaration needs it.
//
// Another provider's generated package can be missing, and so can the names of the actions in a file that star leaves
// out, because star is about to write it.
func TestBuilds_NeedsOnlyDeclarations(t *testing.T) {

	const source = `package sample

import (
	"context"
	"fmt"

	_ "example.com/another/gen"
	missing "example.com/missing"
	"example.com/nameless"
)

var actions = []string{Greet}

const length = len(Greet)

func Read(ctx context.Context) error { return fmt.Errorf("%v%v", missing.Call(), nameless.Call()) }
`
	provider := newTestProvider()
	builds, err := provider.Builds(writePackage(t, map[string]string{"sample.go": source}), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := describeFunctions(builds[0].Functions), "Read(ctx context.Context) error"; len(got) != 1 ||
		got[0] != want {
		t.Errorf("the functions are %q, want %q", got, want)
	}

	for spelling, want := range map[string]string{
		"missing.Name": "could not import example.com/missing " +
			"(no required module provides package example.com/missing",
		"nameless.Name":                  "could not import example.com/nameless (",
		"[len(actions)]int, other Other": "undefined: Other",
	} {
		folder := writePackage(t, map[string]string{
			"sample.go": strings.Replace(source, "ctx context.Context", "name "+spelling, 1),
		})
		if builds, err := provider.Builds(folder, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("with %s, the builds are %+v with the error %v, want one with %q", spelling, builds, err, want)
		}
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
			"b.go:3:6: Size redeclared in this block",
		},
		"type of itself": {
			map[string]string{"sample.go": sample + "type Size struct{ inner Size }\n"},
			"sample.go:3:6: invalid recursive type: Size refers to itself",
		},
		"import without any files on Windows": {
			map[string]string{
				"sample.go": sample + "import \"example.com/sample/variant\"\n\n" +
					"func Read(value variant.Value) {}\n",
				"variant/value_unix.go": "//go:build unix\n\npackage variant\n\ntype Value struct{}\n",
			},
			"goast.builds: for windows/amd64, windows/arm64: ",
		},
		"method of no type": {
			map[string]string{"sample.go": sample + "func (p *Provider) Read() {}\n"},
			"sample.go:3:10: undefined: Provider",
		},
		"method of another package's type": {
			map[string]string{
				"sample.go": sample + "import \"os\"\n\ntype File = os.File\n\nfunc (f *File) Read() {}\n",
			},
			"sample.go:7:10: cannot define new methods on non-local type ",
		},
		"two programs": {
			map[string]string{"sample.go": sample, "tool.go": "package main\n"},
			"found packages sample (sample.go) and main",
		},
		"two mistakes": {
			map[string]string{"sample.go": sample + "func Read(ctx context.Context) {}\n\nvar name Name\n"},
			"sample.go:5:10: undefined: Name",
		},
		"unknown import": {
			map[string]string{
				"sample.go": sample + "import \"example.com/ctx\"\n\nfunc Read(ctx context.Context) {}\n",
			},
			"sample.go:5:15: undefined: context",
		},
		"two imports with one name": {
			map[string]string{
				"sample.go": sample + "import (\n\t\"context\"\n\t\"example.com/context\"\n)\n\n" +
					"func Read(ctx context.Context) {}\n",
			},
			"sample.go:5:2: context redeclared in this block",
		},
		"two imports with a dot": {
			map[string]string{
				"sample.go": sample + "import (\n\t. \"context\"\n\t. \"example.com/context\"\n)\n\n" +
					"func Read(ctx Context) {}\n",
			},
			"Context redeclared in this block",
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
			name: "package that isn't called like its folder", imports: `"example.com/formatwire"`,
			spelling: "payload.Value",
			want:     "example.com/formatwire.Value", parts: []string{"example.com/formatwire.Value"},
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
			name: "alias in another package", imports: `"example.com/names"`, spelling: "[]names.Ctx",
			want: "[]context.Context", parts: []string{"context.Context"},
		},
		{
			name: "generic alias in another package", imports: `"example.com/names"`, spelling: "names.View[names.Ctx]",
			want: "[]*context.Context", parts: []string{"context.Context"},
		},
		{
			name: "struct in another package", imports: `"example.com/names"`, spelling: "names.Session",
			want: "example.com/names.Session", parts: []string{"example.com/names.Session", "context.Context"},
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
			name: "type that hides Go's own", imports: `"context"`, declared: "type string = context.Context",
			spelling: "[]string", want: "[]context.Context", parts: []string{"context.Context"},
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

			t.Parallel()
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

// --- Mistakes ---

// TestMistakes_FindsWhatGoRefuses proves that generated code is checked with everything that Go compiles with it.
//
// Only the mistakes in the generated files count. The files by hand have others, which are for Go's compiler to report.
func TestMistakes_FindsWhatGoRefuses(t *testing.T) {

	folder := writePackage(t, map[string]string{
		"gen/by_hand.go": "package sample\n\nimport \"example.com/missing\"\n\nvar left = missing.Value\n",
		"gen/old.gen.go": "package sample\n\nvar broken = undefined\n",
		"sample.go": `package sample

import "example.com/module/pkg/op"

type Token interface {
	op.Resource
	sealed()
}

type token struct{ op.ResourceBase }

func (t *token) sealed() {}

func DiscoverAny() (op.Resource, error) { return nil, nil }

func DiscoverText() (string, error) { return "", nil }

func DiscoverToken() (Token, error) { return nil, nil }

var wrong int = "hello"

func local() { undefined() }
`,
		"sample_unix.go":    "//go:build unix\n\npackage sample\n\nfunc OnlyUnix() {}\n",
		"sample_windows.go": "package sample\n\nconst Greet = 1\n",
	})
	const wrapper = `package sample

import (
	"example.com/module/pkg/op"
	provider "example.com/sample"
)

func find() (op.Resource, error) { return provider.Call() }
`
	const test = `package sample_test

import (
	"testing"

	provider "example.com/sample"
	_ "example.com/sample/gen"
)

func TestCall(t *testing.T) {
	found := provider.Call
	t.Log(found)
}
`

	for _, c := range []struct{ name, file, text, call, want string }{
		{"the package's own interface", "gen/token.gen.go", wrapper, "DiscoverToken()", ""},
		{"a broader interface", "gen/token.gen.go", wrapper, "DiscoverAny()", ""},
		{"a type that is no resource", "gen/token.gen.go", wrapper, "DiscoverText()",
			"string does not implement op.Resource (missing method resourceBase)"},
		{"a function that isn't there", "gen/token.gen.go", wrapper, "DiscoverLink()",
			"undefined: provider.DiscoverLink"},
		{"a function that Windows lacks", "gen/token.gen.go", wrapper + "\nvar _ = provider.OnlyUnix\n",
			"DiscoverAny()", "undefined: provider.OnlyUnix"},
		{"a name of a file by hand", "gen/token.gen.go", "package sample\n\nvar left = 1\n", "",
			"left redeclared in this block"},
		{"another package's name", "gen/token.gen.go", "package gen\n", "", "package gen; expected package sample"},
		{"a name that is taken on Windows", "names.gen.go", "package sample\n\nconst Greet = 2\n", "",
			"Greet redeclared in this block"},
		{"a test with another generated name", "gen/token.gen_test.go", test, "Hello", ""},
		{"a test with a mistake", "gen/token.gen_test.go", test, "DiscoverText()", "returns 2 values"},
	} {
		files := map[string]string{"names.gen.go": "package sample\n\nconst Hello = 1\n"}
		files[c.file] = strings.Replace(c.text, "Call()", c.call, 1)
		if strings.HasSuffix(c.file, "_test.go") {
			files[c.file] = strings.Replace(c.text, "provider.Call", "provider."+c.call, 1)
		}
		mistakes, err := newTestProvider().Mistakes(folder, files, []string{"gen/old.gen.go"})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		place := filepath.Join(folder, c.file) + ":"
		if found := strings.Join(mistakes, "\n"); c.want == "" && found != "" || c.want != "" &&
			(len(mistakes) != 1 || !strings.HasPrefix(found, place) || !strings.Contains(found, c.want)) {
			t.Errorf("%s: the mistakes are\n%s\nwant one in %s with %q, or none for none", c.name, found, place, c.want)
		}
	}
}

// TestMistakes_FollowsImports proves that generated code is checked for each meaning that an imported package has.
//
// The files by hand are the same on every system. On Windows alone, a type that the code takes for a resource is none.
func TestMistakes_FollowsImports(t *testing.T) {

	const byHand = `package sample

import "example.com/sample/variant"

func Discover() (variant.Token, error) { panic("") }
`
	const wrapper = `package sample

import (
	"example.com/module/pkg/op"
	provider "example.com/sample"
)

func find() (op.Resource, error) { return provider.Discover() }
`
	const direct = `package sample

import (
	"example.com/module/pkg/op"
	"example.com/sample/variant"
)

var _ op.Resource = *new(variant.Token)
`
	const test = `package sample_test

import sample "example.com/sample/gen"

func double(n int) int { return n + n }

var _ = double(sample.Found)
`
	files := func(byHand, windows string) map[string]string {
		const header = "package variant\n\nimport \"example.com/module/pkg/op\"\n\ntype Resource = op.Resource\n\n"
		return map[string]string{
			"sample.go": byHand, "variant/token_unix.go": "//go:build unix\n\n" + header + "type Token = Resource\n",
			"variant/token_windows.go": header + "type Token = " + windows + "\n",
		}
	}
	for _, c := range []struct {
		name, byHand, windows string
		generated             map[string]string
		want                  string
	}{
		{"result of the package's function", byHand, "string", map[string]string{"gen/token.gen.go": wrapper},
			"string does not implement"},
		{"the same on Windows", byHand, "Resource", map[string]string{"gen/token.gen.go": wrapper}, ""},
		{"import of the generated code", "package sample\n", "string", map[string]string{"gen/token.gen.go": direct},
			"string does not implement"},
		{"import of a generated test", "package sample\n", "string", map[string]string{
			"gen/token.gen_test.go": strings.Replace(direct, "package sample", "package sample_test", 1),
		}, "string does not implement"},
		{"names of the generated code itself", "package sample\n", "string", map[string]string{
			"gen/found.gen.go": "package sample\n\nconst Found = 1\n", "gen/found.gen_test.go": test,
		}, ""},
	} {
		mistakes, err := newTestProvider().Mistakes(writePackage(t, files(c.byHand, c.windows)), c.generated, nil)
		if found := strings.Join(mistakes, "\n"); err != nil || c.want == "" && found != "" ||
			c.want != "" && !strings.Contains(found, c.want) {
			t.Errorf("%s: the mistakes are %q with the error %v, want %q", c.name, found, err, c.want)
		}
	}
}

// TestMistakes_StopsAtUnreadableCode proves that a check without all files finds no code without mistakes.
func TestMistakes_StopsAtUnreadableCode(t *testing.T) {

	const sample = "package sample\n"
	for name, c := range map[string]struct{ byHand, generated map[string]string }{
		"file by hand":        {map[string]string{"sample.go": sample + "var ("}, nil},
		"file by hand in gen": {map[string]string{"sample.go": sample, "gen/by_hand.go": sample + "var ("}, nil},
		"generated file":      {map[string]string{"sample.go": sample}, map[string]string{"gen/a.gen.go": "package"}},
		"header by hand":      {map[string]string{"sample.go": sample, "gen/by_hand.go": "var"}, nil},
	} {
		if mistakes, err := newTestProvider().Mistakes(writePackage(t, c.byHand), c.generated, nil); err == nil {
			t.Errorf("%s: Mistakes returned %q, want an error", name, mistakes)
		}
	}
	if mistakes, err := newTestProvider().Mistakes(filepath.Join(t.TempDir(), "missing"), nil, nil); err == nil {
		t.Errorf("a missing folder has the mistakes %q, want an error", mistakes)
	}
}
