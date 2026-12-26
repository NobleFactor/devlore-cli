// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// region HELPER FUNCTIONS

// signatureOf writes a package, and returns the signature of a function in it.
//
// Parameters:
//   - `t`: the test, which ends when the package can't be written.
//   - `files`: the text of each file, by its path in the package's folder.
//   - `name`: the function's name in the file `sample.go`.
//
// Returns:
//   - `SignatureResult`: the types of its parameters and results.
//   - `error`: what Signature failed with.
func signatureOf(t *testing.T, files map[string]string, name string) (SignatureResult, error) {

	t.Helper()
	return newTestProvider().Signature(filepath.Join(writePackage(t, files), "sample.go"), name)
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

// --- EmbeddedTypes ---

// TestEmbeddedTypes_ResolvesEachType proves that an embedded type is known by an import's other name and by an alias.
func TestEmbeddedTypes_ResolvesEachType(t *testing.T) {

	folder := writePackage(t, map[string]string{
		"names.go": "package sample\n\nimport \"example.com/module/pkg/op\"\n\ntype Base = op.ProviderBase\n",
		"sample.go": `package sample

import framework "example.com/module/pkg/op"

type Provider struct {
	framework.ProviderBase
	*Base
	name string
}

type Number int
`,
	})

	for name, want := range map[string][]string{
		"Provider": {"example.com/module/pkg/op.ProviderBase", "*example.com/module/pkg/op.ProviderBase"},
		"Number":   nil,
		"Missing":  nil,
	} {
		embedded, err := newTestProvider().EmbeddedTypes(folder, name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		var got []string
		for _, embeddedType := range embedded {
			got = append(got, embeddedType.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s embeds %v, want %v", name, got, want)
		}
	}
}

// --- Signature ---

// TestSignature_FindsMethodAndFunction proves that Signature tells functions with the same name apart by their types.
func TestSignature_FindsMethodAndFunction(t *testing.T) {

	path := writeTempGoFile(t, `package sample

type Provider struct{}

func (p *Provider) Read(name string) error { return nil }

func (p Provider) Count() int { return 0 }

func Read(number int) {}
`)
	provider := newTestProvider()

	for name, want := range map[string]string{
		"*Provider.Read": "string -> error", "Provider.Read": "string -> error", "Provider.Count": " -> int",
		"Read": "int -> ",
	} {
		signature, err := provider.Signature(path, name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var got strings.Builder
		for _, param := range signature.Params {
			got.WriteString(param.Name)
		}
		got.WriteString(" -> ")
		for _, result := range signature.Results {
			got.WriteString(result.Name)
		}
		if got.String() != want {
			t.Errorf("%s has the signature %q, want %q", name, got.String(), want)
		}
	}

	for _, name := range []string{"", "Write", "Provider", "Provider.Write", "Graph.Read"} {
		if signature, err := provider.Signature(path, name); err == nil {
			t.Errorf("%q has the signature %v, want an error", name, signature)
		}
	}
	if signature, err := provider.Signature(path+".missing", "Read"); err == nil {
		t.Errorf("a missing file has the signature %v, want an error", signature)
	}
}

// TestSignature_HasOneTypeForEachName proves that parameters and results match the names of the function, in order.
func TestSignature_HasOneTypeForEachName(t *testing.T) {

	signature, err := signatureOf(t, map[string]string{"sample.go": `package sample

func Read(a, b string, _ int, more ...bool) (first, second int, err error) { return }
`}, "Read")
	if err != nil {
		t.Fatal(err)
	}

	for name, list := range map[string]struct {
		got  []TypeResult
		want []string
	}{
		"parameters": {signature.Params, []string{"string", "string", "int", "[]bool"}},
		"results":    {signature.Results, []string{"int", "int", "error"}},
	} {
		var got []string
		for _, resolved := range list.got {
			got = append(got, resolved.Name)
		}
		if !slices.Equal(got, list.want) {
			t.Errorf("the %s have the types %v, want %v", name, got, list.want)
		}
	}
}

// TestSignature_RefusesUnclearImport proves that Signature names the import that hides where a type comes from.
func TestSignature_RefusesUnclearImport(t *testing.T) {

	for want, source := range map[string]string{
		"sample.go:5:15: no import is called context": `package sample

import "example.com/ctx"

func Read(ctx context.Context) {}
`,
		"sample.go:8:15: context can be example.com/go-context or context": `package sample

import (
	"example.com/go-context"
	"context"
)

func Read(ctx context.Context) {}
`,
		"sample.go:8:15: Context can be from context or example.com/context": `package sample

import (
	. "context"
	. "example.com/context"
)

func Read(ctx Context) {}
`,
	} {
		_, err := signatureOf(t, map[string]string{"sample.go": source}, "Read")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Signature ended with %v, want an error with %q", err, want)
		}
	}
}

// TestSignature_ResolvesWhatSpellingHides proves that Signature reads Go as its compiler does, and not as text.
func TestSignature_ResolvesWhatSpellingHides(t *testing.T) {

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
			want: "context.Context", parts: []string{"Ctx", "context.Context"},
		},
		{
			name: "alias over two lines", imports: `"context"`,
			declared: "type (\n\tCtx =\n\t\t(context.Context) // in parentheses\n)",
			spelling: "Ctx", want: "context.Context", parts: []string{"Ctx", "context.Context"},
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
			want: "*context.Context", parts: []string{"First", "Second", "context.Context"},
		},
		{
			name: "same name in files that don't belong to the package", others: map[string]string{
				"child/code.go":  "package child\n\nimport \"context\"\n\ntype Code = context.Context\n",
				"sample_test.go": "package sample\n\nimport \"context\"\n\ntype Code = context.Context\n",
				"tool.go":        "package main\n\nimport \"context\"\n\ntype Code = context.Context\n",
				"broken.gen.go":  "package sample\n\nimport \"context\"\n\ntype Code = context.Context }\n",
			},
			declared: "type Code string", spelling: "Code", want: "Code", parts: []string{"Code", "string"},
		},
		{
			name: "alias for each system", others: map[string]string{
				"code_linux.go":   "package sample\n\nimport \"context\"\n\ntype Code = context.Context\n",
				"code_windows.go": "package sample\n\ntype Code = string\n",
			},
			spelling: "Code", want: "string", parts: []string{"Code", "context.Context", "string"},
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
			name: "generic alias", imports: `"context"`, declared: "type Set[T comparable] = map[T]bool",
			spelling: "Set[context.Context]",
			want:     "map[T]bool[context.Context]", parts: []string{"Set", "T", "bool", "context.Context"},
		},
		{
			name: "generic type with two parameters", imports: `"context"`, declared: "type Pair[A, B any] struct{}",
			spelling: "Pair[string, context.Context]",
			want:     "Pair[string, context.Context]", parts: []string{"Pair", "string", "context.Context"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			files := map[string]string{"sample.go": "package sample\n\nimport (\n" + c.imports + "\n)\n\n" +
				c.declared + "\n\nfunc Read(value " + c.spelling + ") {}\n"}
			maps.Copy(files, c.others)
			signature, err := signatureOf(t, files, "Read")
			if err != nil {
				t.Fatal(err)
			}
			if got := signature.Params[0]; got.Name != c.want || !slices.Equal(got.Parts, c.parts) {
				t.Errorf("%s is %s with the parts %v, want %s with %v",
					c.spelling, got.Name, got.Parts, c.want, c.parts)
			}
		})
	}
}

// --- Types ---

// TestTypes_ReadsPackageAlone proves that Types leaves out the tests, the folders below, and broken generated files.
func TestTypes_ReadsPackageAlone(t *testing.T) {

	folder := writePackage(t, map[string]string{
		"broken.gen.go":   "package sample\n\ntype Broken struct\n",
		"child/broken.go": "package child\n\ntype Broken struct\n",
		"child/child.go":  "package child\n\n// Provider is another one.\ntype Provider struct{}\n",
		"provider.go": `package sample

// Provider is one.
//
// +devlore:surface=script
type Provider struct{}

func local() {
	type hidden int
}
`,
		"sample_test.go": "package sample\n\ntype Fixture int\n",
		"sizes.go": `package sample

// The sizes.
type (
	Size int

	// Width has a comment of its own.
	Width = Size
)
`,
	})

	got, err := newTestProvider().Types(folder)
	want := []TypeDeclarationResult{
		{Name: "Provider", Doc: "Provider is one.\n\n+devlore:surface=script"},
		{Name: "Size", Doc: "The sizes."},
		{Name: "Width", Doc: "Width has a comment of its own."},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Types returned %v with the error %v, want %v", got, err, want)
	}
}

// TestTypes_RefusesBrokenFile proves that a syntax error ends Types and all that needs it, and that each says where.
func TestTypes_RefusesBrokenFile(t *testing.T) {

	folder := writePackage(t, map[string]string{
		"provider.go": "package sample\n\nfunc Read() {}\n",
		"sizes.go":    "package sample\n\ntype Size struct\n",
	})
	provider := newTestProvider()

	_, typesErr := provider.Types(folder)
	_, embeddedErr := provider.EmbeddedTypes(folder, "Size")
	_, signatureErr := provider.Signature(filepath.Join(folder, "provider.go"), "Read")
	for name, err := range map[string]error{
		"Types": typesErr, "EmbeddedTypes": embeddedErr, "Signature": signatureErr,
	} {
		if err == nil || !strings.Contains(err.Error(), "sizes.go:3:18: ") {
			t.Errorf("%s ended with %v, want the place of the syntax error", name, err)
		}
	}

	if got, err := provider.Types(filepath.Join(folder, "missing")); err == nil {
		t.Errorf("a missing folder has the types %v, want an error", got)
	}
}
