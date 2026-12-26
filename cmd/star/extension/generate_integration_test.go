// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

//go:build integration

package extension

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// region HELPER FUNCTIONS

// announcement returns the announcement that star generated for a type in a module's package `sample`.
//
// Parameters:
//   - `t`: the test, which ends when there is none.
//   - `module`: the module's folder, from sampleModule.
//   - `name`: the type's name, as a script calls it.
//
// Returns:
//   - `string`: the text of the file, with one blank for each run of blanks and line ends.
func announcement(t *testing.T, module, name string) string {

	t.Helper()

	code, err := os.ReadFile(filepath.Join(module, "sample", "gen", name+".gen.go"))
	if err != nil {
		t.Fatalf("read the generated code: %v", err)
	}
	return strings.Join(strings.Fields(string(code)), " ")
}

// generateSample writes files into a module, and generates the code of its package `sample`.
//
// Parameters:
//   - `t`: the test, which ends when star doesn't have the command.
//   - `module`: the module's folder, from sampleModule.
//   - `files`: the text of each file to write, by its path in the module.
//
// Returns:
//   - `error`: what the command failed with.
func generateSample(t *testing.T, module string, files map[string]string) error {

	t.Helper()

	writeTree(t, module, files)
	t.Chdir(module)

	app := NewApplication(&cobra.Command{Use: "star"})
	t.Cleanup(func() { _ = app.Close() })
	if err := app.LoadExtensionsFrom(filepath.Join(module, "star", "extensions")); err != nil {
		t.Fatalf("load the generator: %v", err)
	}

	command, ok := app.Commands()["devlore actions generate"]
	if !ok {
		t.Fatal(`command "devlore actions generate" is not registered`)
	}
	_, err := command.Run(nil, "sample")
	return err
}

// sampleFiles lists a module's files, except for Go's own, the generator, and star's copies of what it replaced.
//
// Parameters:
//   - `t`: the test, which ends when the folder can't be read.
//   - `module`: the module's folder, from sampleModule.
//
// Returns:
//   - `[]string`: the files' paths in the module, with slashes, sorted.
func sampleFiles(t *testing.T, module string) []string {

	t.Helper()

	var names []string
	err := filepath.WalkDir(module, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(module, path)
		if err != nil {
			return err
		}
		if name == "star" || name == ".devlore" {
			return filepath.SkipDir
		}
		if !entry.IsDir() && name != "go.mod" && name != "go.sum" {
			names = append(names, filepath.ToSlash(name))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("list %s: %v", module, err)
	}

	slices.Sort(names)
	return names
}

// sampleModule makes a module that has no package yet, and a copy of the generator.
//
// star reads and writes only below the folder that it runs in, so the generator's templates have to be there. Go has to
// find pkg/op, so the module requires this checkout, with all that this one requires.
//
// Parameters:
//   - `t`: the test, which ends when the module can't be made.
//
// Returns:
//   - `string`: the module's folder.
func sampleModule(t *testing.T) string {

	t.Helper()

	root, err := findProjectRoot()
	if err != nil {
		t.Fatalf("find the project's root: %v", err)
	}
	module, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve the module's folder: %v", err)
	}

	generator := filepath.Join("star", "extensions", "com.noblefactor.devlore.Actions")
	if err := os.CopyFS(filepath.Join(module, generator), os.DirFS(filepath.Join(root, generator))); err != nil {
		t.Fatalf("copy the generator: %v", err)
	}

	texts := map[string]string{}
	for _, name := range []string{"go.mod", "go.sum"} {
		text, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		texts[name] = string(text)
	}
	const checkout = "github.com/NobleFactor/devlore-cli"
	texts["go.mod"] = strings.Replace(texts["go.mod"], "module "+checkout, "module example.com/fixture", 1) +
		"\nrequire " + checkout + " v0.0.0\n" +
		"\nreplace " + checkout + " => " + strconv.Quote(filepath.ToSlash(root)) + "\n"
	writeTree(t, module, texts)
	return module
}

// sampleProvider writes the source of a provider with one action.
//
// Parameters:
//   - `directive`: a line for the end of the provider's doc comment.
//   - `imports`: lines for the import block, besides the one of pkg/op.
//   - `more`: declarations to add at the end.
//
// Returns:
//   - `string`: the text of the package's provider.go.
func sampleProvider(directive, imports, more string) string {

	return `package sample

import (
	` + imports + `
	"github.com/NobleFactor/devlore-cli/pkg/op"
)

// Provider is a fixture.
//
// ` + directive + `
type Provider struct {
	op.ProviderBase
}

// NewProvider makes one.
func NewProvider(environment *op.RuntimeEnvironment) *Provider { return nil }

// Greet returns a greeting.
func (p *Provider) Greet(name string) string { return "hello " + name }
` + more
}

// sampleResource writes the source of one resource: an interface, the struct behind it, and the constructor.
//
// Parameters:
//   - `name`: the interface's name. The struct has the same name with a small first letter.
//   - `imports`: lines for the import block, besides the one of pkg/op.
//   - `more`: declarations to add at the end.
//
// Returns:
//   - `string`: the text of a file of the package.
func sampleResource(name, imports, more string) string {

	structName := strings.ToLower(name[:1]) + name[1:]
	return `package sample

import (
	` + imports + `
	"github.com/NobleFactor/devlore-cli/pkg/op"
)

// ` + name + ` is a fixture.
type ` + name + ` interface {
	op.Resource
	sealedResource()
}

type ` + structName + ` struct{ op.ResourceBase }

func (r *` + structName + `) sealedResource() {}

// Discover` + name + ` finds one.
func Discover` + name + `(environment *op.RuntimeEnvironment, value any) (` + name + `, error) { return nil, nil }
` + more
}

// sampleTexts reads a module's files, except for those that sampleFiles leaves out.
//
// Parameters:
//   - `t`: the test, which ends when a file can't be read.
//   - `module`: the module's folder, from sampleModule.
//
// Returns:
//   - `map[string]string`: the text of each file, by its path in the module.
func sampleTexts(t *testing.T, module string) map[string]string {

	t.Helper()

	texts := map[string]string{}
	for _, name := range sampleFiles(t, module) {
		text, err := os.ReadFile(filepath.Join(module, name))
		if err != nil {
			t.Fatal(err)
		}
		texts[name] = string(text)
	}
	return texts
}

// endregion

// --- Generate ---

// TestGenerate_AcceptsOtherParameter asserts that star refuses nothing that only looks like a context.
func TestGenerate_AcceptsOtherParameter(t *testing.T) {

	for name, more := range map[string]string{
		"alias in a comment": `
type Code string

/*
type Code = context.Context
*/

func (p *Provider) Read(code Code) string { return "" }`,
		"field of a struct": `
type Options struct{ Parent context.Context }

func (p *Provider) Read(options Options) string { return "" }`,
		"field of a struct from another package": `
func (p *Provider) Read(request *http.Request) string { return "" }`,
		"parameter of a function": `
func (p *Provider) Read(run func(ctx context.Context) error) string { return "" }`,
		"type called unknown": `
type unknown string

func (p *Provider) Read(names []unknown) string { return "" }`,
	} {
		t.Run(name, func(t *testing.T) {

			module := sampleModule(t)
			err := generateSample(t, module, map[string]string{
				"sample/provider.go": sampleProvider("", `"context"
	"net/http"`, more),
			})
			if err != nil {
				t.Fatalf("generate: %v", err)
			}
			got, want := announcement(t, module, "provider"), `"Read": {ParameterNames: []string{`
			if !strings.Contains(got, want) {
				t.Errorf("the announcement lacks %s:\n%s", want, got)
			}
		})
	}
}

// TestGenerate_AnnouncesTypesBehindResource asserts that star finds the types that a script gets from a resource.
//
// It finds them in a package with a provider and in one without: a type that a method of the resource returns, a type
// that a method of that one returns, and a type with a property. A resource's method has no companion, whatever its
// name begins with.
func TestGenerate_AnnouncesTypesBehindResource(t *testing.T) {

	resource := sampleResource("Resource", "", `
type Line struct{}

func (l *Line) Print(words []string) string { return "" }

type Repair struct{}

func (p *Repair) Finish(reason string) string { return "" }

type Session struct{}

func (s *Session) Next(count int) *Line { return nil }

type Setting struct{}

// Value reads the setting.
//
// +devlore:property
func (s *Setting) Value() string { return "" }

func (r *resource) Open(name string) (*Session, error) { return nil, nil }

func (r *resource) CompensateOpen(name string) (*Repair, error) { return nil, nil }
`)
	for name, files := range map[string]map[string]string{
		"with a provider": {
			"sample/provider.go": sampleProvider("", "", ""), "sample/resource.go": resource,
		},
		"without a provider": {"sample/resource.go": resource},
	} {
		t.Run(name, func(t *testing.T) {

			module := sampleModule(t)
			if err := generateSample(t, module, files); err != nil {
				t.Fatalf("generate: %v", err)
			}
			for name, want := range map[string]string{
				"line":     `"Print": {ParameterNames: []string{"words"}}`,
				"repair":   `"Finish": {ParameterNames: []string{"reason"}}`,
				"resource": `map[string][]string{ "Open": {"name"}, "CompensateOpen": {"name"}, }`,
				"session":  `"Next": {ParameterNames: []string{"count"}}`,
				"setting":  `"Value": {ParameterNames: []string{}, Modifiers: op.ModifierProperty}`,
			} {
				if got := announcement(t, module, name); !strings.Contains(got, want) {
					t.Errorf("the announcement of %s lacks %s:\n%s", name, want, got)
				}
			}
		})
	}
}

// TestGenerate_DeletesFilesOfLostPackage asserts that a package without a provider or a resource loses star's files.
//
// The files show that there was one. So star takes a folder without a declaration and without such files for a mistake.
// Another generator's file shows nothing.
func TestGenerate_DeletesFilesOfLostPackage(t *testing.T) {

	module := sampleModule(t)
	remove := func(name string) {
		if err := os.Remove(filepath.Join(module, "sample", name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := generateSample(t, module, map[string]string{
		"sample/helpers.go":    "package sample\n",
		"sample/provider.go":   sampleProvider("", "", ""),
		"sample/resource.go":   sampleResource("Resource", "", ""),
		"sample/schema.gen.go": "// Code generated by schema-gen; DO NOT EDIT.\n\npackage sample\n",
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	remove("provider.go")
	remove("resource.go")
	if err := generateSample(t, module, nil); err != nil {
		t.Fatalf("without a declaration: %v", err)
	}
	want := []string{"sample/helpers.go", "sample/schema.gen.go"}
	if got := sampleFiles(t, module); !slices.Equal(got, want) {
		t.Errorf("without a declaration, the module holds\n%v, want\n%v", got, want)
	}

	mistake := "no provider and no resource in sample"
	if err := generateSample(t, module, nil); err == nil || !strings.Contains(err.Error(), mistake) {
		t.Errorf("without star's files, generate ended with %v, want an error with %q", err, mistake)
	}
}

// TestGenerate_DeletesFilesOfLostSurface asserts that a provider's files follow its surfaces, and no others go.
//
// The others are written by hand, or by another generator. It may give its files the same endings as star's, and it may
// quote the line with which star marks a file.
func TestGenerate_DeletesFilesOfLostSurface(t *testing.T) {

	module := sampleModule(t)
	const mark = "// Code generated by go.render; DO NOT EDIT.\n"
	schema := "// Code generated by schema-gen; DO NOT EDIT.\n\npackage "
	writeTree(t, module, map[string]string{
		"sample/gen/by_hand.go":         "package sample\n",
		"sample/gen/by_hand_test.go":    "package sample\n",
		"sample/gen/comment.gen.go":     "/*\n" + mark + "*/\npackage sample\n\n" + mark + "const comment = 1\n",
		"sample/gen/literal.gen.go":     schema + "sample\n\nconst literal = `\n" + mark + "`\n",
		"sample/gen/schema.gen.go":      schema + "sample\n",
		"sample/gen/schema.gen_test.go": schema + "sample\n",
		"sample/schema.gen.go":          schema + "sample\n",
		"sample/schema.gen_test.go":     schema + "sample\n",
	})
	always := append(sampleFiles(t, module),
		"sample/gen/provider.gen.go", "sample/gen/receiver_type.gen_test.go", "sample/provider.go")
	steps := []struct {
		directive string
		files     []string
	}{
		{"both surfaces", []string{
			"sample/action_names.gen.go", "sample/gen/action.gen_test.go", "sample/gen/module.gen_test.go",
		}},
		{"+devlore:surface=script", []string{"sample/gen/module.gen_test.go"}},
		{"+devlore:surface=workflow", []string{"sample/action_names.gen.go", "sample/gen/action.gen_test.go"}},
	}

	for _, step := range steps {
		if err := generateSample(t, module, map[string]string{
			"sample/provider.go": sampleProvider(step.directive, "", ""),
		}); err != nil {
			t.Fatalf("%s: %v", step.directive, err)
		}

		want := append(slices.Clone(always), step.files...)
		slices.Sort(want)
		if got := sampleFiles(t, module); !slices.Equal(got, want) {
			t.Errorf("%s: the module holds\n%v, want\n%v", step.directive, got, want)
		}
	}
}

// TestGenerate_DeletesFileOfLostType asserts that a returned type and a resource take their files along.
func TestGenerate_DeletesFileOfLostType(t *testing.T) {

	session := `
// Session is a returned type.
type Session struct{}

// Read returns a line.
func (s *Session) Read(name string) string { return name }

// Open returns a session.
func (p *Provider) Open() (*Session, error) { return nil, nil }
`
	cases := []struct {
		name          string
		before, after map[string]string
		lost          string
	}{
		{
			"returned type",
			map[string]string{"sample/provider.go": sampleProvider("", "", session)},
			map[string]string{"sample/provider.go": sampleProvider("", "", "")},
			"sample/gen/session.gen.go",
		},
		{
			"resource of a provider",
			map[string]string{
				"sample/provider.go": sampleProvider("", "", ""),
				"sample/resource.go": sampleResource("Resource", "", ""),
			},
			map[string]string{"sample/resource.go": "package sample\n"},
			"sample/gen/resource.gen.go",
		},
		{
			"resource without a provider",
			map[string]string{
				"sample/link.go":     sampleResource("Link", "", ""),
				"sample/resource.go": sampleResource("Resource", "", ""),
			},
			map[string]string{"sample/link.go": "package sample\n"},
			"sample/gen/link.gen.go",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			module := sampleModule(t)
			if err := generateSample(t, module, c.before); err != nil {
				t.Fatalf("with the type: %v", err)
			}
			before := sampleFiles(t, module)
			if !slices.Contains(before, c.lost) {
				t.Fatalf("with the type, the module holds %v, without %s", before, c.lost)
			}

			if err := generateSample(t, module, c.after); err != nil {
				t.Fatalf("without the type: %v", err)
			}
			want := slices.DeleteFunc(before, func(name string) bool { return name == c.lost })
			if got := sampleFiles(t, module); !slices.Equal(got, want) {
				t.Errorf("without the type, the module holds\n%v, want\n%v", got, want)
			}
		})
	}
}

// TestGenerate_FollowsAliases asserts that a returned type gets its file by whatever name a method returns it.
//
// A script reaches the same methods through each name. So star has to know their parameters, and to refuse a context.
func TestGenerate_FollowsAliases(t *testing.T) {

	const session = `
type Session struct{}

func (s *Session) Read(name string) string { return name }
`
	cases := []struct{ name, result, declared string }{
		{"its own name", "*Session", session},
		{"alias", "*View", session + "\ntype View = Session\n"},
		{"alias in parentheses", "(*(View))", session + "\ntype View = (Session)\n"},
		{"alias of an alias of a pointer", "Handle", session + "\ntype Handle = Pointer\n\ntype Pointer = *Session\n"},
		{"alias with a type parameter", "*View[string]", session + "\ntype View[T any] = Session\n"},
		{"alias as the receiver", "*Session", strings.Replace(session, "s *Session", "s *View", 1) +
			"\ntype View = Session\n"},
		{"alias that Go exports", "*session", strings.ReplaceAll(session, "Session", "session") +
			"\ntype Session = session\n"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			module := sampleModule(t)
			more := c.declared + "\nfunc (p *Provider) Open() (" + c.result + ", error) { return nil, nil }\n"
			if err := generateSample(t, module, map[string]string{
				"sample/provider.go": sampleProvider("", "", more),
			}); err != nil {
				t.Fatalf("generate: %v", err)
			}
			got := announcement(t, module, "session")
			for _, want := range []string{
				"reflect.TypeFor[provider.Session]()", `"Read": {ParameterNames: []string{"name"}}`,
			} {
				if !strings.Contains(got, want) {
					t.Errorf("the announcement lacks %s:\n%s", want, got)
				}
			}

			more = strings.Replace(more, "name string", "ctx context.Context", 1)
			err := generateSample(t, module, map[string]string{
				"sample/provider.go": sampleProvider("", `"context"
	"net/http"`, more),
			})
			if want := "ession.Read takes a context.Context"; err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("with a context, generate ended with %v, want an error with %q", err, want)
			}
		})
	}
}

// TestGenerate_RefusesContextParameter asserts that star refuses a context in every parameter, and writes nothing.
//
// Neither a script nor pkg/op has a context to give, whatever the file calls it.
func TestGenerate_RefusesContextParameter(t *testing.T) {

	const context = " takes a context.Context"
	session := `
// Session is a returned type.
type Session struct{}

// Open returns a session.
func (p *Provider) Open() (*Session, error) { return nil, nil }

// Read takes a context.
func (s *Session) Read(ctx context.Context) string { return "" }
`
	resourceRead := `
// Read takes a context.
func (r *resource) Read(ctx context.Context) (string, error) { return "", nil }
`
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"by its own name", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
func (p *Provider) Read(ctx context.Context) string { return "" }`)}, "Provider.Read" + context},
		{"renamed import", map[string]string{"sample/provider.go": sampleProvider("", `stdctx "context"`, `
func (p *Provider) Read(ctx stdctx.Context) string { return "" }`)}, "Provider.Read" + context},
		{"dot import", map[string]string{"sample/provider.go": sampleProvider("", `. "context"`, `
func (p *Provider) Read(ctx Context) string { return "" }`)}, "Provider.Read" + context},
		{"second parameter", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
func (p *Provider) Read(name string, ctx context.Context) string { return "" }`)}, "Provider.Read" + context},
		{"variadic parameter", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
func (p *Provider) Read(contexts ...context.Context) string { return "" }`)}, "Provider.Read" + context},
		{"in parentheses", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
func (p *Provider) Read(ctx (context.Context)) string { return "" }`)}, "Provider.Read" + context},
		{"map key", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
func (p *Provider) Read(names map[context.Context]string) string { return "" }`)}, "Provider.Read" + context},
		{"in containers", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
func (p *Provider) Read(all map[string][]chan *context.Context) string { return "" }`)}, "Provider.Read" + context},
		{"type of its own", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
type Contexts []context.Context

func (p *Provider) Read(all Contexts) string { return "" }`)}, "Provider.Read" + context},
		{"embedded", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
type Session interface{ context.Context }

type Options struct{ Session }

func (p *Provider) Read(options Options) string { return "" }`)}, "Provider.Read" + context},
		{"alias with a comment in it", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
type Ctx = /* the standard one */
	context.Context

func (p *Provider) Read(ctx Ctx) string { return "" }`)}, "Provider.Read" + context},
		{"alias", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
type Ctx = (context.Context) // in parentheses

func (p *Provider) Read(ctx Ctx) string { return "" }`)}, "Provider.Read" + context},
		{"alias of an alias, in other files", map[string]string{
			"sample/names.go": "package sample\n\ntype (\n\tFirst  = *Second\n\tNumber int\n)\n",
			"sample/other.go": "package sample\n\nimport stdctx \"context\"\n\ntype Second = stdctx.Context\n",
			"sample/provider.go": sampleProvider("", "", `
func (p *Provider) Read(ctx []First) string { return "" }`),
		}, "Provider.Read" + context},
		{"alias from another package", map[string]string{
			"requests/requests.go": "package requests\n\nimport \"context\"\n\ntype Request = context.Context\n",
			"sample/provider.go": sampleProvider("", `"example.com/fixture/requests"`, `
func (p *Provider) Read(request requests.Request) string { return "" }`),
		}, "Provider.Read" + context},
		{"embedded in another package", map[string]string{
			"requests/requests.go": "package requests\n\nimport \"context\"\n\n" +
				"type Session struct{ context.Context }\n",
			"sample/provider.go": sampleProvider("", `"example.com/fixture/requests"`, `
func (p *Provider) Read(sessions map[string]*requests.Session) string { return "" }`),
		}, "Provider.Read" + context},
		{"returned type", map[string]string{
			"sample/provider.go": sampleProvider("", `"context"`, session),
		}, "Session.Read" + context},
		{"resource of a provider", map[string]string{
			"sample/provider.go": sampleProvider("", "", ""),
			"sample/resource.go": sampleResource("Resource", `"context"`, resourceRead),
		}, "Resource.Read" + context},
		{"resource without a provider", map[string]string{
			"sample/resource.go": sampleResource("Resource", `"context"`, resourceRead),
		}, "Resource.Read" + context},
		{"resource's method that star doesn't announce", map[string]string{
			"sample/resource.go": sampleResource("Resource", `"context"`, `
func (r *resource) Touch(ctx context.Context) error { return nil }
`),
		}, "Resource.Touch" + context},
		{"resource's parameter without a name", map[string]string{
			"sample/resource.go": sampleResource("Resource", `"context"`, `
func (r *resource) Read(_ context.Context) (string, error) { return "", nil }
`),
		}, "Resource.Read" + context},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			module := sampleModule(t)
			err := generateSample(t, module, c.files)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("generate ended with %v, want an error that %s", err, c.want)
			}
			want := slices.Sorted(maps.Keys(c.files))
			if got := sampleFiles(t, module); !slices.Equal(got, want) {
				t.Errorf("the module holds\n%v, want the sources alone:\n%v", got, want)
			}
		})
	}
}

// TestGenerate_KeepsLinesShort asserts that no line is wider than the 120 columns that the Go standard allows.
//
// A list of parameters that just fits stays on its line. One with a letter more gets a line for each name. The list of
// a method that makes a claim has more room, because it has a line of its own.
func TestGenerate_KeepsLinesShort(t *testing.T) {

	params := func(letters int) string {
		return strings.Repeat("a", letters/2) + ", " + strings.Repeat("b", letters-letters/2) + " string"
	}
	module := sampleModule(t)
	err := generateSample(t, module, map[string]string{"sample/provider.go": sampleProvider("", "", `
func (p *Provider) Fits(`+params(64)+`) string { return "" }

func (p *Provider) Long(`+params(65)+`) string { return "" }

// Exact makes a claim.
//
// +devlore:claim=deterministic
func (p *Provider) Exact(`+params(71)+`) string { return "" }

// Wider makes a claim.
//
// +devlore:claim=deterministic
func (p *Provider) Wider(`+params(72)+`) string { return "" }`)})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	full := 0
	for name, text := range sampleTexts(t, module) {
		for line := range strings.Lines(text) {
			columns := len(strings.ReplaceAll(strings.TrimRight(line, "\n"), "\t", "    "))
			if strings.Contains(name, ".gen") && columns > 120 {
				t.Errorf("%s has a line with %d columns: %s", name, columns, line)
			}
			if strings.Contains(line, "ParameterNames") && columns == 120 {
				full++
			}
		}
	}
	if full != 2 {
		t.Errorf("%d lists of parameters fill a line, want those of Fits and of Exact:\n%s", full,
			announcement(t, module, "provider"))
	}
}

// TestGenerate_KnowsPackageByItsName asserts that star finds an import by the name in its package clause, as Go does.
//
// The package's folder can have another name.
func TestGenerate_KnowsPackageByItsName(t *testing.T) {

	module := sampleModule(t)
	if err := generateSample(t, module, map[string]string{
		"formatwire/payload.go": "package payload\n\ntype Value struct{}\n",
		"sample/provider.go": sampleProvider("", `"example.com/fixture/formatwire"`, `
func (p *Provider) Send(value payload.Value) string { return "" }
`),
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}
	got, want := announcement(t, module, "provider"), `"Send": {ParameterNames: []string{"value"}}`
	if !strings.Contains(got, want) {
		t.Errorf("the announcement lacks %s:\n%s", want, got)
	}
}

// TestGenerate_KnowsRenamedFramework asserts that star knows the types of pkg/op by any name that a file gives them.
//
// It has to know them for a provider's base, for a resource's constructor, for the activation record, which no script
// is asked for, and for the recovery stack, which shows that an action needs that record and isn't deterministic.
func TestGenerate_KnowsRenamedFramework(t *testing.T) {

	const framework = `"github.com/NobleFactor/devlore-cli/pkg/op"`
	provider := sampleProvider("", "", `
// Read returns a line.
func (p *Provider) Read(activation *op.ActivationRecord, name string) string { return name }
`)
	refusals := map[string]string{
		"compensable action Provider.Remove": sampleProvider("", "", `
// Remove lacks the activation record.
func (p *Provider) Remove(name string) (string, *op.RecoveryStack, error) { return name, nil, nil }
`),
		"method Remove: claims deterministic": sampleProvider("", "", `
// Remove changes something, whatever it claims.
//
// +devlore:claim=deterministic
func (p *Provider) Remove(activation *op.ActivationRecord) (string, *op.RecoveryStack, error) { return "", nil, nil }
`),
	}
	resource := sampleResource("Link", "", "")
	cases := []struct {
		name   string
		rename *strings.Replacer
	}{
		{"its own name", strings.NewReplacer()},
		{"renamed import", strings.NewReplacer(framework, "framework "+framework, "op.", "framework.")},
		{"aliases", strings.NewReplacer(
			"*op.ActivationRecord", "Activation", "op.ProviderBase", "Base", "op.RecoveryStack", "Stack",
			"op.RuntimeEnvironment", "Environment",
		)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			module := sampleModule(t)
			if err := generateSample(t, module, map[string]string{
				"sample/names.go": "package sample\n\nimport " + framework + "\n\ntype (\n" +
					"\tActivation  = *op.ActivationRecord\n\tBase        = op.ProviderBase\n" +
					"\tEnvironment = op.RuntimeEnvironment\n\tStack       = op.RecoveryStack\n)\n",
				"sample/link.go":     c.rename.Replace(resource),
				"sample/provider.go": c.rename.Replace(provider),
			}); err != nil {
				t.Fatalf("generate: %v", err)
			}

			got, want := announcement(t, module, "provider"), `"Read": {ParameterNames: []string{"name"}}`
			if !strings.Contains(got, want) {
				t.Errorf("the announcement lacks %s:\n%s", want, got)
			}
			if got, want := sampleFiles(t, module), "sample/gen/link.gen.go"; !slices.Contains(got, want) {
				t.Errorf("the module holds\n%v, without the resource's file %s", got, want)
			}

			for want, source := range refusals {
				err := generateSample(t, module, map[string]string{"sample/provider.go": c.rename.Replace(source)})
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("generate ended with %v, want an error with %q", err, want)
				}
			}
		})
	}

	// Go lets a package import pkg/op with a dot unless the package declares a name of pkg/op itself, such as Provider.
	t.Run("dot import", func(t *testing.T) {

		module := sampleModule(t)
		if err := generateSample(t, module, map[string]string{
			"sample/link.go": strings.NewReplacer(framework, ". "+framework, "op.", "").Replace(resource),
		}); err != nil {
			t.Fatalf("generate: %v", err)
		}
		if got, want := sampleFiles(t, module), "sample/gen/link.gen.go"; !slices.Contains(got, want) {
			t.Errorf("the module holds\n%v, without the resource's file %s", got, want)
		}
	})
}

// TestGenerate_DryRunChangesNothing asserts that a dry run neither writes a file nor deletes an obsolete one.
func TestGenerate_DryRunChangesNothing(t *testing.T) {

	module := sampleModule(t)
	if err := generateSample(t, module, map[string]string{
		"sample/provider.go": sampleProvider("", "", ""),
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}
	before := sampleFiles(t, module)

	DryRun = true
	t.Cleanup(func() { DryRun = false })
	if err := generateSample(t, module, map[string]string{
		"sample/link.go":     sampleResource("Link", "", ""),
		"sample/provider.go": sampleProvider("+devlore:surface=script", "", ""),
	}); err != nil {
		t.Fatalf("dry run: %v", err)
	}

	want := append(before, "sample/link.go")
	slices.Sort(want)
	if got := sampleFiles(t, module); !slices.Equal(got, want) {
		t.Errorf("after a dry run, the module holds\n%v, want\n%v", got, want)
	}
}

// TestGenerate_LeavesOutOtherPackages asserts that what isn't in a provider's package changes nothing in its code.
//
// The folders below it hold packages of their own, and Go leaves out some files beside it. All of them can use the same
// names for something else.
func TestGenerate_LeavesOutOtherPackages(t *testing.T) {

	provider := sampleProvider("", "", `
type Code string

func (p *Provider) Read(code Code) string { return "" }
`)
	other := strings.Replace(sampleProvider("+devlore:surface=script", `"context"`, `
type Code = context.Context

type GreetPlanner struct{}

type Thing struct{ op.ResourceBase }

func DiscoverThing(environment *op.RuntimeEnvironment, value any) (*Thing, error) { return nil, nil }

func Greet() {}

func (p *Provider) Write(code Code) string { return "" }
`), "package sample", "package other", 1)

	alone, among := sampleModule(t), sampleModule(t)
	if err := generateSample(t, alone, map[string]string{"sample/provider.go": provider}); err != nil {
		t.Fatalf("generate the provider alone: %v", err)
	}
	if err := generateSample(t, among, map[string]string{
		"sample/_draft.go": "package sample\n\nfunc broken( {\n", "sample/aaa/other.go": other,
		"sample/provider.go": provider, "sample/zzz/other.go": other,
		"sample/tool.go": "//go:build ignore\n\n" + strings.Replace(other, "package other", "package main", 1),
	}); err != nil {
		t.Fatalf("generate the provider among others: %v", err)
	}

	names := sampleFiles(t, alone)
	want := append(slices.Clone(names),
		"sample/_draft.go", "sample/aaa/other.go", "sample/tool.go", "sample/zzz/other.go")
	slices.Sort(want)
	if got := sampleFiles(t, among); !slices.Equal(got, want) {
		t.Fatalf("among others, the module holds\n%v, want\n%v", got, want)
	}
	for _, name := range names {
		got, gotErr := os.ReadFile(filepath.Join(among, name))
		want, wantErr := os.ReadFile(filepath.Join(alone, name))
		if gotErr != nil || wantErr != nil || string(got) != string(want) {
			t.Errorf("among others, %s holds\n%s (%v), want\n%s (%v)", name, got, gotErr, want, wantErr)
		}
	}
}

// TestGenerate_NamesMethodsAsEngineDoes asserts that star leaves out no exported method, and names each as pkg/op does.
//
// Go exports names in every alphabet, and pkg/op separates a word from a digit before it. For pkg/op, <Name>Planned
// belongs to <Name>, so it is a method like any other when there is no <Name>.
func TestGenerate_NamesMethodsAsEngineDoes(t *testing.T) {

	module := sampleModule(t)
	if err := generateSample(t, module, map[string]string{
		"sample/provider.go": sampleProvider("", "", `
type ÜberSicht struct{}

func (u *ÜberSicht) Read2Files(größe2Tief int) string { return "" }

func (p *Provider) Öffne2Dateien(größe2Tief int) *ÜberSicht { return nil }

func (p *Provider) GreetPlanned(name string) (string, error) { return name, nil }

func (p *Provider) ListPlanned() string { return "" }
`),
		"sample/übung.go": `package sample

import "github.com/NobleFactor/devlore-cli/pkg/op"

type Übung interface {
	op.Resource
	Read2Files(größe2Tief int) string
}

type übung struct{ op.ResourceBase }

func (ü *übung) Read2Files(größe2Tief int) string { return "" }

func DiscoverÜbung(environment *op.RuntimeEnvironment, value any) (Übung, error) { return nil, nil }
`,
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	for name, want := range map[string]string{
		"provider": `map[string]op.MethodMetadata{ "Greet": {ParameterNames: []string{"name"}}, ` +
			`"ListPlanned": {ParameterNames: []string{}}, ` +
			`"Öffne2Dateien": {ParameterNames: []string{"größe2_tief"}}, }`,
		"über_sicht": `map[string]op.MethodMetadata{ "Read2Files": {ParameterNames: []string{"größe2_tief"}}, }`,
		"übung":      `map[string][]string{ "Read2Files": {"größe2_tief"}, }`,
	} {
		if got := announcement(t, module, name); !strings.Contains(got, want) {
			t.Errorf("the announcement of %s lacks %s:\n%s", name, want, got)
		}
	}
	names := sampleTexts(t, module)["sample/action_names.gen.go"]
	for _, want := range []string{`"sample.greet"`, `"sample.list_planned"`, `"sample.öffne2_dateien"`} {
		if !strings.Contains(names, want) {
			t.Errorf("the names of the actions lack %s:\n%s", want, names)
		}
	}
}

// TestGenerate_NamesSourceTypes asserts that a resource's typed constructor tells which types of Starlark it takes.
//
// It tells so in its constraint, whatever that is called, and whatever the file calls Starlark's package.
func TestGenerate_NamesSourceTypes(t *testing.T) {

	module := sampleModule(t)
	if err := generateSample(t, module, map[string]string{
		"sample/resource.go": sampleResource("Resource", `lark "go.starlark.net/starlark"`, `
type Function = *lark.Function

type Source interface{ Function | lark.String | string }

func NewResource[T Source](environment *op.RuntimeEnvironment, value T) (Resource, error) { return nil, nil }
`),
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	got := announcement(t, module, "resource")
	for _, want := range []string{
		`"go.starlark.net/starlark"`,
		"reflect.TypeFor[starlark.String](), reflect.TypeFor[*starlark.Function](), ) }",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the announcement lacks %s:\n%s", want, got)
		}
	}
}

// TestGenerate_ReadsTypeBehindSpelling asserts that parentheses and aliases change nothing in a method's announcement.
func TestGenerate_ReadsTypeBehindSpelling(t *testing.T) {

	provider := sampleProvider("", "", `
type (
	Count  = int
	Names  = []string
	Values = map[string]any
)

func (p *Provider) List(args []string) string { return "" }

func (p *Provider) Set(kwargs map[string]any) string { return "" }

// Wait has defaults.
//
// +devlore:defaults count=3,names=nobody
func (p *Provider) Wait(count int, names []string) string { return "" }
`)

	for name, spelling := range map[string]*strings.Replacer{
		"plain": strings.NewReplacer(),
		"parentheses": strings.NewReplacer(
			"args []string", "args ([]string)", "kwargs map[string]any", "kwargs (map[string]any)",
			"count int", "count (int)", "names []string", "names ([]string)",
		),
		"aliases": strings.NewReplacer(
			"args []string", "args Names", "kwargs map[string]any", "kwargs Values",
			"count int", "count Count", "names []string", "names Names",
		),
	} {
		t.Run(name, func(t *testing.T) {

			module := sampleModule(t)
			if err := generateSample(t, module, map[string]string{
				"sample/provider.go": spelling.Replace(provider),
			}); err != nil {
				t.Fatalf("generate: %v", err)
			}
			got := announcement(t, module, "provider")
			for _, want := range []string{
				`"List": {ParameterNames: []string{"*args"}}`,
				`"Set": {ParameterNames: []string{"**kwargs"}}`,
				`"Wait": {ParameterNames: []string{"count?=3", "names?"}}`,
			} {
				if !strings.Contains(got, want) {
					t.Errorf("the announcement lacks %s:\n%s", want, got)
				}
			}
		})
	}
}

// TestGenerate_RefusesDifferenceBetweenSystems asserts that a provider needs the same announcement on every system.
//
// The generated code is the same everywhere. So a method for one system alone would break the build of the others.
func TestGenerate_RefusesDifferenceBetweenSystems(t *testing.T) {

	const wave = "package sample\n\n// Wave waves.\nfunc (p *Provider) Wave() string { return \"\" }\n"
	module := sampleModule(t)
	files := map[string]string{"sample/provider.go": sampleProvider("", "", ""), "sample/wave_windows.go": wave}
	err := generateSample(t, module, files)
	for _, want := range []string{"gen/provider.gen.go", " on windows/amd64, windows/arm64 than on darwin/amd64, "} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("with a method for Windows alone, generate ended with %v, want an error with %q", err, want)
		}
	}
	if got := sampleTexts(t, module); !maps.Equal(got, files) {
		t.Errorf("the module holds\n%v, want the sources alone", slices.Sorted(maps.Keys(got)))
	}

	// Every system has one of the first two files, and every processor has the feature that the third one asks for.
	files["sample/wave_unix.go"] = "//go:build unix\n\n" + wave
	files["sample/level.go"] = "//go:build !amd64 || amd64.v1\n\n" + strings.ReplaceAll(wave, "Wave", "Level")
	if err := generateSample(t, module, files); err != nil {
		t.Fatalf("with two methods for each system, generate ended with %v", err)
	}
	for _, want := range []string{`"Level": {`, `"Wave": {`} {
		if got := announcement(t, module, "provider"); !strings.Contains(got, want) {
			t.Errorf("the announcement lacks %s:\n%s", want, got)
		}
	}
}

// TestGenerate_RefusesOtherResult asserts that a resource's constructor has to give something that is a resource.
//
// It can promise less than the resource's own type, because the engine asks for no more.
func TestGenerate_RefusesOtherResult(t *testing.T) {

	const resource = "sample/resource.go"
	const constructor = "(Resource, error) { return nil, nil }"
	module := sampleModule(t)
	source := sampleResource("Resource", "", "")
	if err := generateSample(t, module, map[string]string{
		resource: strings.Replace(source, constructor, "(op.Resource, error) { return nil, nil }", 1),
	}); err != nil {
		t.Fatalf("with a constructor that promises any resource, generate ended with %v", err)
	}

	before := sampleTexts(t, module)
	before[resource] = strings.Replace(source, constructor, `(string, error) { return "", nil }`, 1)
	err := generateSample(t, module, map[string]string{resource: before[resource]})
	if want := "string does not implement op.Resource"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("with a constructor of a string, generate ended with %v, want an error with %q", err, want)
	}
	if got := sampleTexts(t, module); !maps.Equal(got, before) {
		t.Errorf("the module holds\n%v, want the files as they were", got)
	}
}

// TestGenerate_RefusesWhatNobodyCanUse asserts that star writes nothing that Go couldn't compile or nobody could call.
func TestGenerate_RefusesWhatNobodyCanUse(t *testing.T) {

	const resource = "sample/resource.go"
	const provider = "sample/provider.go"
	const redeclared = "Greet redeclared in this block"
	cases := []struct{ name, file, text, want string }{
		{"returned type that Go doesn't export", provider, sampleProvider("", "", `
type session struct{}

func (s *session) Read() string { return "" }

func (p *Provider) Open() *session { return nil }
`), "star can't announce the type session"},
		{"two returned types for one file", provider, sampleProvider("", "", `
type URL struct{}

func (u *URL) Read() string { return "" }

type Url struct{}

func (u *Url) Read() string { return "" }

func (p *Provider) First() *URL { return nil }

func (p *Provider) Second() *Url { return nil }
`), "star needs gen/url.gen.go for two types, and Url is the second one"},
		{"returned type whose file Go would leave out", provider, sampleProvider("", "", `
type TableWindows struct{}

func (t *TableWindows) Read() string { return "" }

func (p *Provider) Open() *TableWindows { return nil }
`), "Go would leave out gen/table_windows.gen.go on some systems"},
		{"planner with a type parameter", provider, sampleProvider("", "", `
type GreetPlanner[T any] struct{ op.ActionPlanner }
`), "star can't announce the type GreetPlanner"},
		{"method with a type parameter", provider, sampleProvider("", "", `
func (p *Provider) Read[T any](value T) string { return "" }
`), "Provider.Read has type parameters"},
		{"provider with a type parameter", provider,
			strings.NewReplacer("type Provider struct", "type Provider[T any] struct", "*Provider)", "*Provider[T])",
				"*Provider {", "*Provider[int] {").Replace(sampleProvider("", "", "")),
			"star can't announce the type Provider"},
		{"provider that is an alias", provider,
			strings.Replace(sampleProvider("", "", ""),
				"type Provider struct", "type Provider = provider\n\ntype provider struct", 1),
			"Provider is an alias in sample"},
		{"resource that is an alias", resource,
			strings.Replace(sampleResource("Resource", "", ""),
				"type Resource interface", "type Resource = link\n\ntype link interface", 1),
			"for a type T that the package itself defines"},
		{"constructor of no type", resource, sampleResource("Resource", "", `
func DiscoverLink(environment *op.RuntimeEnvironment, value any) (Resource, error) { return nil, nil }
`), "DiscoverLink takes what a resource's constructor takes"},
		{"constructor without an error", resource,
			strings.Replace(sampleResource("Resource", "", ""),
				"(Resource, error) { return nil, nil }", "Resource { return nil }", 1),
			"DiscoverResource takes what a resource's constructor takes"},
		{"resource that is a struct", resource, `package sample

import "github.com/NobleFactor/devlore-cli/pkg/op"

type Resource struct{ op.ResourceBase }

func (r *Resource) Read(name string) string { return name }

func DiscoverResource(environment *op.RuntimeEnvironment, value any) (*Resource, error) { return nil, nil }
`, "star can't find the struct behind the resource Resource: "},
		{"resource whose struct has another name", resource,
			strings.NewReplacer("type resource struct", "type link struct", "*resource)", "*link)").
				Replace(sampleResource("Resource", "", "")),
			"star can't find the struct behind the resource Resource: "},
		{"action with the name of a variable", provider, sampleProvider("", "", `
var Greet = "hello"
`), redeclared},
		{"action with the name of a constant", provider, sampleProvider("", "", `
const Hello, Greet = 1, 2
`), redeclared},
		{"action with the name of a function", provider, sampleProvider("", "", `
func Greet() {}
`), redeclared},
		{"action with the name of a type", provider, sampleProvider("", "", `
type Greet struct{}
`), redeclared},
		{"provider without its constructor", provider,
			strings.Replace(sampleProvider("", "", ""), "func NewProvider(", "func newProvider(", 1),
			"undefined: provider.NewProvider"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			module := sampleModule(t)
			err := generateSample(t, module, map[string]string{c.file: c.text})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("generate ended with %v, want an error with %q", err, c.want)
			}
			if got, want := sampleFiles(t, module), []string{c.file}; !slices.Equal(got, want) {
				t.Errorf("the module holds\n%v, want the source alone:\n%v", got, want)
			}
		})
	}
}

// TestGenerate_ReplacesOnlyItsOwn asserts that star changes nothing when it needs the name of another program's file.
func TestGenerate_ReplacesOnlyItsOwn(t *testing.T) {

	const schema = "// Code generated by schema-gen; DO NOT EDIT.\n\n"
	const constant = "\n\nconst SchemaVersion = 7\n"
	source := map[string]string{"sample/provider.go": sampleProvider("", "", `
type Session struct{}

func (s *Session) Read() string { return "" }

func (p *Provider) Open() *Session { return nil }
`)}
	for name, text := range map[string]string{
		"sample/action_names.gen.go":           schema + "package sample" + constant,
		"sample/gen/action.gen_test.go":        "package sample" + constant,
		"sample/gen/provider.gen.go":           "package sample" + constant,
		"sample/gen/receiver_type.gen_test.go": schema + "package broken {",
		"sample/gen/session.gen.go":            schema + "package sample" + constant,
	} {
		t.Run(name, func(t *testing.T) {

			module := sampleModule(t)
			files := maps.Clone(source)
			files[name] = text
			err := generateSample(t, module, files)
			if want := "these files lack star's mark, and star needs their names: " + name; err == nil ||
				!strings.Contains(err.Error(), want) {
				t.Errorf("generate ended with %v, want an error with %q", err, want)
			}
			if got := sampleTexts(t, module); !maps.Equal(got, files) {
				t.Errorf("the module holds\n%v, want the two files as they were", got)
			}
		})
	}
}

// TestGenerate_StopsAtAnotherGeneratorsMistake asserts that a broken file of another generator is a mistake, too.
//
// The provider can be in that file. So star can't tell whether it is gone, not even when the file is empty.
func TestGenerate_StopsAtAnotherGeneratorsMistake(t *testing.T) {

	module := sampleModule(t)
	source := "// Code generated by schema-gen; DO NOT EDIT.\n\n" + sampleProvider("", "", "")
	if err := generateSample(t, module, map[string]string{"sample/schema.gen.go": source}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	want := sampleTexts(t, module)
	for _, broken := range []string{"", source + "\nfunc broken( {\n"} {
		want["sample/schema.gen.go"] = broken
		err := generateSample(t, module, map[string]string{"sample/schema.gen.go": broken})
		place := filepath.Join("sample", "schema.gen.go") + ":"
		if err == nil || !strings.Contains(err.Error(), place) {
			t.Errorf("generate ended with %v, want an error with %q", err, place)
		}
		if got := sampleTexts(t, module); !maps.Equal(got, want) {
			t.Errorf("the module holds\n%v, want\n%v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
		}
	}
}

// TestGenerate_StopsAtMistake asserts that star changes nothing for a package that is broken or incomplete.
//
// What such a package declares can't be told from what somebody deleted. The error names the place.
func TestGenerate_StopsAtMistake(t *testing.T) {

	module := sampleModule(t)
	files := map[string]string{
		"sample/provider.go": sampleProvider("", "", ""),
		"sample/resource.go": sampleResource("Resource", "", ""),
	}
	if err := generateSample(t, module, files); err != nil {
		t.Fatalf("generate: %v", err)
	}
	before := sampleFiles(t, module)
	provider, methods, _ := strings.Cut(files["sample/provider.go"], "// Greet ")

	for name, c := range map[string]struct{ file, text, want string }{
		"syntax error in the provider": {
			"sample/provider.go", "package sample\n\nfunc broken( {\n",
			filepath.Join("sample", "provider.go") + ":3:14: ",
		},
		"syntax error beside it": {
			"sample/resource.go", "package sample\n\nfunc broken( {\n",
			filepath.Join("sample", "resource.go") + ":3:14: ",
		},
		"provider without methods": {"sample/provider.go", provider, "the Provider struct in sample has no methods"},
		"methods without a provider": {
			"sample/provider.go", "package sample\n\n// Greet " + methods,
			"undefined: Provider",
		},
		"provider without its base": {
			"sample/provider.go", strings.Replace(files["sample/provider.go"], "\top.ProviderBase\n", "", 1),
			"Provider struct must embed op.ProviderBase",
		},
	} {
		err := generateSample(t, module, map[string]string{c.file: c.text})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: generate ended with %v, want an error with %q", name, err, c.want)
		}
		if got := sampleFiles(t, module); !slices.Equal(got, before) {
			t.Errorf("%s: the module holds\n%v, want\n%v", name, got, before)
		}
		writeTree(t, module, files)
	}
}

// TestGenerate_RepairsBrokenGeneratedFile asserts that an error in a file of star's own doesn't stop star.
//
// A run that somebody ends halfway leaves such a file, and so does a merge with a conflict. When the conflict is above
// star's mark, star doesn't know the file for its own, and names it.
func TestGenerate_RepairsBrokenGeneratedFile(t *testing.T) {

	module := sampleModule(t)
	files := map[string]string{"sample/provider.go": sampleProvider("", "", "")}
	if err := generateSample(t, module, files); err != nil {
		t.Fatalf("generate: %v", err)
	}
	want := sampleTexts(t, module)
	for _, name := range []string{"sample/action_names.gen.go", "sample/gen/provider.gen.go"} {
		text := want[name]
		conflict := strings.Replace(text, "package sample", "<<<<<<< ours\npackage sample", 1)
		for _, broken := range []string{"", conflict, text[:len(text)/2]} {
			if err := generateSample(t, module, map[string]string{name: broken}); err != nil {
				t.Errorf("generate: %v", err)
			}
			if got := sampleTexts(t, module); !maps.Equal(got, want) {
				t.Errorf("after %q in %s, the module holds\n%v, want\n%v", broken, name, got, want)
			}
		}
	}

	files["sample/action_names.gen.go"] = "<<<<<<< ours\n" + want["sample/action_names.gen.go"]
	place := filepath.Join("sample", "action_names.gen.go") + ":1:1: "
	if err := generateSample(t, module, files); err == nil || !strings.Contains(err.Error(), place) {
		t.Errorf("with a conflict above the mark, generate ended with %v, want an error with %q", err, place)
	}
}
