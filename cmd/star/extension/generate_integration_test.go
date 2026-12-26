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
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// region HELPER FUNCTIONS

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

// sampleFiles lists a module's files, except for go.mod, the generator, and star's copies of what it replaced.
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
		if !entry.IsDir() && name != "go.mod" {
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
// star reads and writes only below the folder that it runs in, so the generator's templates have to be there.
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
	writeTree(t, module, map[string]string{"go.mod": "module example.com/fixture\n\ngo 1.27\n"})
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

// Greet returns a greeting.
func (p *Provider) Greet(name string) string { return "hello " + name }
` + more
}

// sampleResource writes the source of one resource type and its constructor.
//
// Parameters:
//   - `name`: the type's name.
//   - `imports`: lines for the import block, besides the one of pkg/op.
//   - `more`: declarations to add at the end.
//
// Returns:
//   - `string`: the text of a file of the package.
func sampleResource(name, imports, more string) string {

	return `package sample

import (
	` + imports + `
	"github.com/NobleFactor/devlore-cli/pkg/op"
)

// ` + name + ` is a fixture.
type ` + name + ` struct {
	op.ResourceBase
}

// Discover` + name + ` finds one.
func Discover` + name + `(environment *op.RuntimeEnvironment, value any) (*` + name + `, error) { return nil, nil }
` + more
}

// endregion

// --- Generate ---

// TestGenerate_DeletesFilesOfLostSurface asserts that a provider's files follow its surfaces, and no others go.
func TestGenerate_DeletesFilesOfLostSurface(t *testing.T) {

	module := sampleModule(t)
	writeTree(t, module, map[string]string{
		"sample/gen/by_hand.go":      "package gen\n",
		"sample/gen/by_hand_test.go": "package gen\n",
	})
	always := []string{
		"sample/gen/by_hand.go", "sample/gen/by_hand_test.go", "sample/gen/provider.gen.go",
		"sample/gen/receiver_type.gen_test.go", "sample/provider.go",
	}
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

// TestGenerate_RefusesContextParameter asserts that star refuses a context in every parameter, and writes nothing.
//
// Neither a script nor pkg/op has a context to give, whatever name the file imports it by.
func TestGenerate_RefusesContextParameter(t *testing.T) {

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
func (r *Resource) Read(ctx context.Context) (string, error) { return "", nil }
`
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"by its own name", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
func (p *Provider) Read(ctx context.Context) string { return "" }`)}, "Provider.Read"},
		{"renamed import", map[string]string{"sample/provider.go": sampleProvider("", `stdctx "context"`, `
func (p *Provider) Read(ctx stdctx.Context) string { return "" }`)}, "Provider.Read"},
		{"dot import", map[string]string{"sample/provider.go": sampleProvider("", `. "context"`, `
func (p *Provider) Read(ctx Context) string { return "" }`)}, "Provider.Read"},
		{"second parameter", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
func (p *Provider) Read(name string, ctx context.Context) string { return "" }`)}, "Provider.Read"},
		{"variadic parameter", map[string]string{"sample/provider.go": sampleProvider("", `"context"`, `
func (p *Provider) Read(contexts ...context.Context) string { return "" }`)}, "Provider.Read"},
		{"returned type", map[string]string{
			"sample/provider.go": sampleProvider("", `"context"`, session),
		}, "Session.Read"},
		{"resource of a provider", map[string]string{
			"sample/provider.go": sampleProvider("", "", ""),
			"sample/resource.go": sampleResource("Resource", `"context"`, resourceRead),
		}, "Resource.Read"},
		{"resource without a provider", map[string]string{
			"sample/resource.go": sampleResource("Resource", `"context"`, resourceRead),
		}, "Resource.Read"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			module := sampleModule(t)
			err := generateSample(t, module, c.files)
			if err == nil || !strings.Contains(err.Error(), c.want+" takes a context.Context") {
				t.Errorf("generate ended with %v, want an error that %s takes a context.Context", err, c.want)
			}
			want := slices.Sorted(maps.Keys(c.files))
			if got := sampleFiles(t, module); !slices.Equal(got, want) {
				t.Errorf("the module holds\n%v, want the sources alone:\n%v", got, want)
			}
		})
	}
}

// TestGenerate_LeavesOutActivationOfRenamedFramework asserts that no script is asked for an activation record.
//
// The file imports pkg/op by a name of its own.
func TestGenerate_LeavesOutActivationOfRenamedFramework(t *testing.T) {

	module := sampleModule(t)
	if err := generateSample(t, module, map[string]string{
		"sample/provider.go": sampleProvider("", "", ""),
		"sample/read.go": `package sample

import framework "github.com/NobleFactor/devlore-cli/pkg/op"

// Read returns a line.
func (p *Provider) Read(activation *framework.ActivationRecord, name string) string { return name }
`,
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	code, err := os.ReadFile(filepath.Join(module, "sample", "gen", "provider.gen.go"))
	if err != nil {
		t.Fatalf("read the generated code: %v", err)
	}
	announced := strings.Join(strings.Fields(string(code)), " ")
	if want := `"Read": {ParameterNames: []string{"name"}}`; !strings.Contains(announced, want) {
		t.Errorf("the generated code lacks %s:\n%s", want, code)
	}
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
