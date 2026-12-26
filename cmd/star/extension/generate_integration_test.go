// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

//go:build integration

package extension

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/NobleFactor/devlore-cli/cmd/star/provider/goast/gosource"
)

// Each run of the generator starts the go command once or twice, and that takes long on Windows. So these tests put as
// many samples into one run as they can.
const (
	// framework is the import of pkg/op.
	framework = `"github.com/NobleFactor/devlore-cli/pkg/op"`

	// obsolete is the text of a file that star generated for a declaration that is gone.
	obsolete = gosource.StarMark + "\n\npackage sample\n"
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
	_, err := sampleCommand(t, module).Run(nil, "sample")
	return err
}

// refuseSample checks that star refuses a module's package `sample`, and that it changes no file.
//
// One of star's own files is there without a declaration behind it. star would delete it if it went on.
//
// Parameters:
//   - `t`: the test, which fails when star accepts the package, or changes a file.
//   - `files`: the text of each file, by its path in the module.
//   - `wants`: what the error has to say.
func refuseSample(t *testing.T, files map[string]string, wants ...string) {

	t.Helper()

	files = maps.Clone(files)
	files["sample/gen/obsolete.gen.go"] = obsolete
	module := sampleModule(t)
	err := generateSample(t, module, files)
	for _, want := range wants {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("generate ended with %v, want an error with %q", err, want)
		}
	}
	if got := sampleTexts(t, module); !maps.Equal(got, files) {
		t.Errorf("the module holds\n%v, want the files as they were:\n%v",
			slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(files)))
	}
}

// sampleCommand makes a star that runs in a module, and loads the module's generator.
//
// Parameters:
//   - `t`: the test, which ends when star doesn't have the command.
//   - `module`: the module's folder, from sampleModule.
//
// Returns:
//   - `*Command`: the command that generates a package's code.
func sampleCommand(t *testing.T, module string) *Command {

	t.Helper()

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
	return command
}

// sampleFile writes a file of the package `sample`.
//
// Parameters:
//   - `imports`: the lines of its import block, or "" for none.
//   - `declared`: its declarations.
//
// Returns:
//   - `string`: the file's text.
func sampleFile(imports, declared string) string {

	return "package sample\n\nimport (\n" + imports + "\n)\n\n" + declared + "\n"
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

// sampleProvider writes a provider with one action.
//
// Parameters:
//   - `directive`: a line for the end of the provider's doc comment, or "" for none.
//
// Returns:
//   - `string`: the text of a file of the package `sample`.
func sampleProvider(directive string) string {

	return sampleFile(framework, `// Provider is a fixture.
//
// `+directive+`
type Provider struct {
	op.ProviderBase
}

// NewProvider makes one.
func NewProvider(environment *op.RuntimeEnvironment) *Provider { return nil }

// Greet returns a greeting.
func (p *Provider) Greet(name string) string { return "hello " + name }`)
}

// sampleResource writes a resource: an interface, the struct behind it, and the constructor.
//
// Parameters:
//   - `name`: the interface's name. The struct has the same name with a small first letter.
//
// Returns:
//   - `string`: the text of a file of the package `sample`.
func sampleResource(name string) string {

	structName := strings.ToLower(name[:1]) + name[1:]
	return sampleFile(framework, `// `+name+` is a fixture.
type `+name+` interface {
	op.Resource
	sealedResource()
}

type `+structName+` struct{ op.ResourceBase }

func (r *`+structName+`) sealedResource() {}

// Discover`+name+` finds one.
func Discover`+name+`(environment *op.RuntimeEnvironment, value any) (`+name+`, error) { return nil, nil }`)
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

// workBesideStar lets another program change something while star checks what it would write.
//
// It puts a go command of its own first on PATH, which does the other program's work and then what Go does. star asks
// Go twice. Only the second time does it ask for the package `sample` by its import path, because the generated code
// imports it. By then star has looked at every file.
//
// Parameters:
//   - `t`: the test, which ends when the command can't be made. Windows needs a program and not a script, so there it
//     doesn't run.
//   - `work`: the other program's work, as a line for a shell.
func workBesideStar(t *testing.T, work string) {

	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("a script can't stand in for a program on Windows")
	}
	path, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in *example.com/fixture/sample*)\n\t" + work + "\nesac\n" +
		"exec '" + path + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(folder, "go"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", folder+string(filepath.ListSeparator)+os.Getenv("PATH"))
}

// endregion

// --- Generate ---

// TestGenerate_AnnouncesResource asserts that star finds all that a script can do with a resource.
//
// These are the values of Starlark that its typed constructor takes, and four kinds of methods: its own, those of a
// type that one of them returns, those of a type that a method of that one returns, and those of a type with a
// property. A resource's method has no companion, whatever its name begins with.
//
// A package can have a resource without a provider. Only such a package can import pkg/op with a dot, because pkg/op
// has the name Provider, too.
func TestGenerate_AnnouncesResource(t *testing.T) {

	resource := sampleResource("Link")
	more := sampleFile(`lark "go.starlark.net/starlark"
	`+framework, `type Function = *lark.Function

type Source interface{ Function | lark.String | string }

func NewLink[T Source](environment *op.RuntimeEnvironment, value T) (Link, error) { return nil, nil }

type Line struct{}

func (l *Line) Print(words []string) string { return "" }

type Repair struct{}

func (r *Repair) Finish(reason string) string { return "" }

type Session struct{}

func (s *Session) Next(count int) *Line { return nil }

type Setting struct{}

// Value reads the setting.
//
// +devlore:property
func (s *Setting) Value() string { return "" }

func (l *link) Open(name string) (*Session, error) { return nil, nil }

func (l *link) CompensateOpen(name string) (*Repair, error) { return nil, nil }`)

	withDot := strings.NewReplacer(framework, ". "+framework, "op.", "")
	for name, files := range map[string]map[string]string{
		"with a provider": {
			"sample/link.go": resource, "sample/more.go": more, "sample/provider.go": sampleProvider(""),
		},
		"without a provider": {
			"sample/link.go": withDot.Replace(resource), "sample/more.go": withDot.Replace(more),
		},
	} {
		t.Run(name, func(t *testing.T) {

			module := sampleModule(t)
			if err := generateSample(t, module, files); err != nil {
				t.Fatalf("generate: %v", err)
			}
			for name, want := range map[string]string{
				"line": `"Print": {ParameterNames: []string{"words"}}`,
				"link": `map[string][]string{ "Open": {"name"}, "CompensateOpen": {"name"}, }, ` +
					"reflect.TypeFor[starlark.String](), reflect.TypeFor[*starlark.Function](), ) }",
				"repair":  `"Finish": {ParameterNames: []string{"reason"}}`,
				"session": `"Next": {ParameterNames: []string{"count"}}`,
				"setting": `"Value": {ParameterNames: []string{}, Modifiers: op.ModifierProperty}`,
			} {
				if got := announcement(t, module, name); !strings.Contains(got, want) {
					t.Errorf("the announcement of %s lacks %s:\n%s", name, want, got)
				}
			}
		})
	}
}

// TestGenerate_ChecksImportsOnEachSystem asserts that star refuses code that Go couldn't compile on one system alone.
//
// The provider has the same files on every system. The type that its constructor returns comes from another package,
// and on Windows it's something else.
func TestGenerate_ChecksImportsOnEachSystem(t *testing.T) {

	files := map[string]string{
		"sample/link.go": strings.Replace(strings.Replace(sampleResource("Link"),
			framework, framework+"\n\t\"example.com/fixture/variant\"", 1),
			"(Link, error) { return nil, nil }", `(variant.Result, error) { panic("") }`, 1),
		"variant/result_unix.go": "//go:build unix\n\npackage variant\n\nimport " + framework +
			"\n\ntype Result = op.Resource\n",
		"variant/result_windows.go": "package variant\n\ntype Result = string\n",
	}
	t.Run("a resource that is a string on Windows", func(t *testing.T) {

		refuseSample(t, files, "string does not implement op.Resource")
	})

	files["variant/result_windows.go"] = "package variant\n\nimport " + framework + "\n\ntype Result = op.Resource\n"
	t.Run("a resource on each system", func(t *testing.T) {

		module := sampleModule(t)
		if err := generateSample(t, module, files); err != nil {
			t.Fatalf("generate: %v", err)
		}
		if want := "return provider.DiscoverLink("; !strings.Contains(announcement(t, module, "link"), want) {
			t.Errorf("the announcement lacks %s", want)
		}
	})
}

// TestGenerate_DeletesFilesOfLostPackage asserts that star cleans up behind a provider, and behind each resource.
//
// Its files show that there was one. So star takes a folder without a declaration and without such files for a mistake.
// Another generator's file shows nothing.
func TestGenerate_DeletesFilesOfLostPackage(t *testing.T) {

	module := sampleModule(t)
	others := map[string]string{
		"sample/helpers.go":    "package sample\n",
		"sample/schema.gen.go": "// Code generated by schema-gen; DO NOT EDIT.\n\npackage sample\n",
	}
	files := maps.Clone(others)
	files["sample/action_names.gen.go"] = obsolete
	files["sample/gen/link.gen.go"] = obsolete
	files["sample/gen/provider.gen.go"] = obsolete
	files["sample/resource.go"] = sampleResource("Resource")
	if err := generateSample(t, module, files); err != nil {
		t.Fatalf("without a provider: %v", err)
	}
	want := []string{"sample/gen/resource.gen.go", "sample/helpers.go", "sample/resource.go", "sample/schema.gen.go"}
	if got := sampleFiles(t, module); !slices.Equal(got, want) {
		t.Errorf("without a provider, the module holds\n%v, want\n%v", got, want)
	}

	if err := os.Remove(filepath.Join(module, "sample", "resource.go")); err != nil {
		t.Fatal(err)
	}
	if err := generateSample(t, module, nil); err != nil {
		t.Fatalf("without a declaration: %v", err)
	}
	if got := sampleTexts(t, module); !maps.Equal(got, others) {
		t.Errorf("without a declaration, the module holds\n%v, want the files of others alone", got)
	}

	mistake := "no provider and no resource in sample"
	if err := generateSample(t, module, nil); err == nil || !strings.Contains(err.Error(), mistake) {
		t.Errorf("without star's files, generate ended with %v, want an error with %q", err, mistake)
	}
}

// TestGenerate_DeletesLostFiles asserts that a surface, a returned type and a resource take star's files along.
//
// No other file goes. The others are written by hand, or by another generator. It may give its files the same endings
// as star's, it may quote the line with which star marks a file, and it may write a part of the provider.
func TestGenerate_DeletesLostFiles(t *testing.T) {

	const mark = gosource.StarMark + "\n"
	const schema = "// Code generated by schema-gen; DO NOT EDIT.\n\npackage sample\n"
	module := sampleModule(t)
	writeTree(t, module, map[string]string{
		"sample/gen/by_hand.go":         "package sample\n",
		"sample/gen/by_hand_test.go":    "package sample\n",
		"sample/gen/comment.gen.go":     "/*\n" + mark + "*/\npackage sample\n\n" + mark + "const comment = 1\n",
		"sample/gen/literal.gen.go":     schema + "\nconst literal = `\n" + mark + "`\n",
		"sample/gen/schema.gen.go":      schema,
		"sample/gen/schema.gen_test.go": schema,
		"sample/schema.gen.go":          schema + "\nfunc (p *Provider) Check() string { return \"\" }\n",
		"sample/schema.gen_test.go":     schema,
	})
	always := append(sampleFiles(t, module), "sample/gen/provider.gen.go", "sample/gen/receiver_type.gen_test.go",
		"sample/link.go", "sample/provider.go", "sample/session.go")

	nothing, link := sampleFile("", ""), sampleResource("Link")
	session := sampleFile("", `type Session struct{}

func (s *Session) Read(name string) string { return name }

func (p *Provider) Open() (*Session, error) { return nil, nil }`)
	for _, step := range []struct {
		directive, link, session string
		files                    []string
	}{
		{"both surfaces", link, session, []string{
			"sample/action_names.gen.go", "sample/gen/action.gen_test.go", "sample/gen/link.gen.go",
			"sample/gen/module.gen_test.go", "sample/gen/session.gen.go",
		}},
		{"+devlore:surface=script", link, nothing, []string{"sample/gen/link.gen.go", "sample/gen/module.gen_test.go"}},
		{"+devlore:surface=workflow", nothing, session, []string{
			"sample/action_names.gen.go", "sample/gen/action.gen_test.go", "sample/gen/session.gen.go",
		}},
	} {
		if err := generateSample(t, module, map[string]string{
			"sample/link.go": step.link, "sample/provider.go": sampleProvider(step.directive),
			"sample/session.go": step.session,
		}); err != nil {
			t.Fatalf("%s: %v", step.directive, err)
		}

		want := append(slices.Clone(always), step.files...)
		slices.Sort(want)
		if got := sampleFiles(t, module); !slices.Equal(got, want) {
			t.Errorf("%s: the module holds\n%v, want\n%v", step.directive, got, want)
		}
		if got, want := announcement(t, module, "provider"), `"Check": {`; !strings.Contains(got, want) {
			t.Errorf("%s: the announcement lacks %s:\n%s", step.directive, want, got)
		}
	}
}

// TestGenerate_DryRunChangesNothing asserts that a dry run neither writes a file nor deletes an obsolete one.
func TestGenerate_DryRunChangesNothing(t *testing.T) {

	DryRun = true
	t.Cleanup(func() { DryRun = false })
	module := sampleModule(t)
	files := map[string]string{"sample/gen/obsolete.gen.go": obsolete, "sample/provider.go": sampleProvider("")}
	writeTree(t, module, files)
	if _, err := sampleCommand(t, module).Run(map[string]string{"imports": "sample.folders"}, "sample"); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if got := sampleTexts(t, module); !maps.Equal(got, files) {
		t.Errorf("after a dry run, the module holds\n%v, want the files as they were", slices.Sorted(maps.Keys(got)))
	}
}

// TestGenerate_KeepsFilledFile asserts that star takes no file from a program that writes it at the same time.
//
// An empty file with a name of star's counts as star's own, because nothing gets lost with it. That's over as soon as
// another program has filled it.
func TestGenerate_KeepsFilledFile(t *testing.T) {

	const schema = "// Code generated by schema-gen; DO NOT EDIT.\n\npackage sample\n"
	for name, c := range map[string]struct{ file, work, left, want string }{
		"file that star would delete": {"sample/gen/obsolete.gen.go", "cp schema.txt ", schema, ""},
		"file that star would write": {
			"sample/gen/provider.gen.go", "cp schema.txt ", schema,
			"these files lack star's mark, and star needs their names: sample/gen/provider.gen.go",
		},
		"file that is gone by then": {"sample/gen/obsolete.gen.go", "rm ", "", ""},
	} {
		t.Run(name, func(t *testing.T) {

			module := sampleModule(t)
			workBesideStar(t, "cd '"+module+"' && "+c.work+c.file+" && cd - >/dev/null")
			err := generateSample(t, module, map[string]string{
				"sample/provider.go": sampleProvider(""), "schema.txt": schema, c.file: "",
			})
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("generate ended with %v, want an error with %q, or none for none", err, c.want)
			}
			if got := sampleTexts(t, module)[c.file]; got != c.left {
				t.Errorf("%s has the text %q, want %q", c.file, got, c.left)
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
	if err := generateSample(t, module, map[string]string{
		"sample/more.go": sampleFile("", `func (p *Provider) Fits(`+params(64)+`) string { return "" }

func (p *Provider) Long(`+params(65)+`) string { return "" }

// Exact makes a claim.
//
// +devlore:claim=deterministic
func (p *Provider) Exact(`+params(71)+`) string { return "" }

// Wider makes a claim.
//
// +devlore:claim=deterministic
func (p *Provider) Wider(`+params(72)+`) string { return "" }`),
		"sample/provider.go": sampleProvider(""),
	}); err != nil {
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

// TestGenerate_LeavesOutOtherPackages asserts that what isn't in a provider's package changes nothing in its code.
//
// The folders below it hold packages of their own, and Go leaves out some files beside it. All of them can use the same
// names for something else.
func TestGenerate_LeavesOutOtherPackages(t *testing.T) {

	other := strings.Replace(sampleProvider("+devlore:surface=script"), "package sample", "package other", 1)
	more := strings.Replace(sampleFile(`"context"
	`+framework, `type Code = context.Context

type GreetPlanner struct{}

type Thing struct{ op.ResourceBase }

func DiscoverThing(environment *op.RuntimeEnvironment, value any) (*Thing, error) { return nil, nil }

func Greet() {}

func (p *Provider) Write(code Code) string { return "" }`), "package sample", "package other", 1)
	files := map[string]string{
		"sample/_draft.go":    "package sample\n\nfunc broken( {\n",
		"sample/aaa/more.go":  more,
		"sample/aaa/other.go": other,
		"sample/code.go": sampleFile("", `type Code string

func (p *Provider) Read(code Code) string { return "" }`),
		"sample/provider.go":  sampleProvider(""),
		"sample/zzz/more.go":  more,
		"sample/zzz/other.go": other,
	}
	module := sampleModule(t)
	if err := generateSample(t, module, files); err != nil {
		t.Fatalf("generate: %v", err)
	}

	want := append(slices.Collect(maps.Keys(files)), "sample/action_names.gen.go", "sample/gen/action.gen_test.go",
		"sample/gen/module.gen_test.go", "sample/gen/provider.gen.go", "sample/gen/receiver_type.gen_test.go")
	slices.Sort(want)
	if got := sampleFiles(t, module); !slices.Equal(got, want) {
		t.Errorf("the module holds\n%v, want\n%v", got, want)
	}
	methods := `map[string]op.MethodMetadata{ "Greet": {ParameterNames: []string{"name"}}, ` +
		`"Read": {ParameterNames: []string{"code"}}, }`
	if got := announcement(t, module, "provider"); !strings.Contains(got, methods) {
		t.Errorf("the announcement lacks %s:\n%s", methods, got)
	}
}

// TestGenerate_NamesFoldersOfImports asserts that star tells make which folders decide what it generates.
//
// A type that another package declares can keep a method from a caller. So star names the package's folder, also when
// only one system needs it, or when only another package imports it.
func TestGenerate_NamesFoldersOfImports(t *testing.T) {

	const folders = "sample.folders"
	wave := func(system, imported string) string {
		return "//go:build " + system + "\n\n" + sampleFile(`"example.com/fixture/`+imported+`"`,
			"func (p *Provider) Wave(value "+imported+".Value) string { return \"\" }")
	}
	module := sampleModule(t)
	writeTree(t, module, map[string]string{
		"far/far.go":         "package far\n\ntype Value struct{}\n",
		"near/near.go":       "package near\n\nimport \"example.com/fixture/far\"\n\ntype Value = far.Value\n",
		"sample/a.go":        wave("unix", "near"),
		"sample/b.go":        wave("windows", "there"),
		"sample/provider.go": sampleProvider(""),
		"there/there.go":     "package there\n\ntype Value struct{}\n",
	})
	if _, err := sampleCommand(t, module).Run(map[string]string{"imports": folders}, "sample"); err != nil {
		t.Fatalf("generate: %v", err)
	}
	if got, want := sampleTexts(t, module)[folders], "far\nnear\nthere\n"; got != want {
		t.Errorf("the folders are %q, want %q", got, want)
	}
}

// TestGenerate_NamesMethodsAsEngineDoes proves that star takes each exported method, and names it as pkg/op does.
//
// Go exports names in every alphabet, and pkg/op separates a word from a digit before it. For pkg/op, <Name>Planned
// belongs to <Name>, so it is a method like any other when there is no <Name>. A method can have any name that Go
// allows, so the generated test for an attribute that isn't there asks for one that no method can have.
func TestGenerate_NamesMethodsAsEngineDoes(t *testing.T) {

	module := sampleModule(t)
	if err := generateSample(t, module, map[string]string{
		"sample/provider.go": sampleProvider(""),
		"sample/übung.go": sampleFile(framework, `type Übung interface {
	op.Resource
	Read2Files(größe2Tief int) string
}

type übung struct{ op.ResourceBase }

func (ü *übung) Read2Files(größe2Tief int) string { return "" }

func DiscoverÜbung(environment *op.RuntimeEnvironment, value any) (Übung, error) { return nil, nil }

type ÜberSicht struct{}

func (u *ÜberSicht) Read2Files(größe2Tief int) string { return "" }

func (p *Provider) Öffne2Dateien(größe2Tief int) *ÜberSicht { return nil }

func (p *Provider) GreetPlanned(name string) (string, error) { return name, nil }

func (p *Provider) ListPlanned() string { return "" }

func (p *Provider) NonexistentMethod() string { return "" }`),
	}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	for name, want := range map[string]string{
		"provider": `map[string]op.MethodMetadata{ "Greet": {ParameterNames: []string{"name"}}, ` +
			`"ListPlanned": {ParameterNames: []string{}}, "NonexistentMethod": {ParameterNames: []string{}}, ` +
			`"Öffne2Dateien": {ParameterNames: []string{"größe2_tief"}}, }`,
		"über_sicht": `map[string]op.MethodMetadata{ "Read2Files": {ParameterNames: []string{"größe2_tief"}}, }`,
		"übung":      `map[string][]string{ "Read2Files": {"größe2_tief"}, }`,
	} {
		if got := announcement(t, module, name); !strings.Contains(got, want) {
			t.Errorf("the announcement of %s lacks %s:\n%s", name, want, got)
		}
	}
	texts := sampleTexts(t, module)
	names := texts["sample/action_names.gen.go"]
	for _, want := range []string{`"sample.greet"`, `"sample.list_planned"`, `"sample.öffne2_dateien"`} {
		if !strings.Contains(names, want) {
			t.Errorf("the names of the actions lack %s:\n%s", want, names)
		}
	}
	_, rest, _ := strings.Cut(texts["sample/gen/module.gen_test.go"], "const unknown = \"")
	if unknown, _, _ := strings.Cut(rest, "\""); !strings.Contains(unknown, " ") {
		t.Errorf("the generated test asks for the attribute %q, which a method can have", unknown)
	}
}

// TestGenerate_ReadsFilesAsGoDoes asserts that star announces what Go makes of a file, and not what it looks like.
//
// Each case is a file of the same provider, with imports of its own. A script reaches the methods of a returned type by
// every name that a method returns it by, so star has to find their parameters behind each of them.
func TestGenerate_ReadsFilesAsGoDoes(t *testing.T) {

	returned := func(name string) string {
		return "reflect.TypeFor[provider." + name + `](), map[string]op.MethodMetadata{ "Read": ` +
			`{ParameterNames: []string{"name"}}, }`
	}
	cases := []struct {
		name     string
		imports  string // the lines of the file's import block
		declared string // its declarations
		file     string // the announcement that star makes of them
		want     string // what that has to say
	}{
		// Parameters that only look as if they had a context in them.
		{
			name: "alias in a comment", declared: `type Code string

/*
type Code = context.Context
*/

func (p *Provider) TakeCode(code Code) string { return "" }`,
			file: "provider", want: `"TakeCode": {ParameterNames: []string{"code"}}`,
		},
		{
			name: "field of a struct", imports: `"context"`, declared: `type Options struct{ Parent context.Context }

func (p *Provider) TakeOptions(choice Options) string { return "" }`,
			file: "provider", want: `"TakeOptions": {ParameterNames: []string{"choice"}}`,
		},
		{
			name: "field of a struct from another package", imports: `"net/http"`,
			declared: `func (p *Provider) TakeRequest(request *http.Request) string { return "" }`,
			file:     "provider", want: `"TakeRequest": {ParameterNames: []string{"request"}}`,
		},
		{
			name: "parameter of a function", imports: `"context"`,
			declared: `func (p *Provider) TakeFunction(run func(ctx context.Context) error) string { return "" }`,
			file:     "provider", want: `"TakeFunction": {ParameterNames: []string{"run"}}`,
		},
		{
			name: "type called unknown", declared: `type unknown string

func (p *Provider) TakeUnknown(names []unknown) string { return "" }`,
			file: "provider", want: `"TakeUnknown": {ParameterNames: []string{"names"}}`,
		},

		// Packages by the name in their package clause, and by the one that a file gives them.
		{
			name: "package that isn't called like its folder", imports: `"example.com/fixture/formatwire"`,
			declared: `func (p *Provider) TakePayload(value payload.Value) string { return "" }`,
			file:     "provider", want: `"TakePayload": {ParameterNames: []string{"value"}}`,
		},
		{
			name: "activation record by a renamed import", imports: "engine " + framework,
			declared: `func (p *Provider) TakeRecord(activation *engine.ActivationRecord, name string) string {
	return ""
}`,
			file: "provider", want: `"TakeRecord": {ParameterNames: []string{"name"}}`,
		},
		{
			name: "activation record by an alias", imports: "engine " + framework, declared: `type (
	Activation  = *engine.ActivationRecord
	Base        = engine.ProviderBase
	Environment = engine.RuntimeEnvironment
)

func (p *Provider) TakeAlias(activation Activation, name string) string { return "" }`,
			file: "provider", want: `"TakeAlias": {ParameterNames: []string{"name"}}`,
		},
		{
			name: "resource whose constructor promises less", imports: "engine " + framework,
			declared: `type Link interface {
	engine.Resource
	sealedLink()
}

type link struct{ engine.ResourceBase }

func (l *link) sealedLink() {}

func DiscoverLink(environment *Environment, value any) (engine.Resource, error) { return nil, nil }`,
			file: "link", want: "return provider.DiscoverLink(runtimeEnvironment, identity)",
		},

		// Parameters that star knows by their types.
		{
			name: "args", declared: `func (p *Provider) List(args []string) string { return "" }`,
			file: "provider", want: `"List": {ParameterNames: []string{"*args"}}`,
		},
		{
			name: "args in parentheses", declared: `func (p *Provider) ListInner(args ([]string)) string { return "" }`,
			file: "provider", want: `"ListInner": {ParameterNames: []string{"*args"}}`,
		},
		{
			name: "args by an alias", declared: `type Names = []string

func (p *Provider) ListNames(args Names) string { return "" }`,
			file: "provider", want: `"ListNames": {ParameterNames: []string{"*args"}}`,
		},
		{
			name: "kwargs", declared: `func (p *Provider) Set(kwargs map[string]any) string { return "" }`,
			file: "provider", want: `"Set": {ParameterNames: []string{"**kwargs"}}`,
		},
		{
			name:     "kwargs in parentheses",
			declared: `func (p *Provider) SetInner(kwargs (map[string]any)) string { return "" }`,
			file:     "provider", want: `"SetInner": {ParameterNames: []string{"**kwargs"}}`,
		},
		{
			name: "kwargs by an alias", declared: `type Values = map[string]any

func (p *Provider) SetValues(kwargs Values) string { return "" }`,
			file: "provider", want: `"SetValues": {ParameterNames: []string{"**kwargs"}}`,
		},
		{
			name: "defaults", declared: `// Wait has defaults.
//
// +devlore:defaults count=3,names=nobody
func (p *Provider) Wait(count int, names []string) string { return "" }`,
			file: "provider", want: `"Wait": {ParameterNames: []string{"count?=3", "names?"}}`,
		},
		{
			name: "defaults in parentheses", declared: `// WaitInner has defaults.
//
// +devlore:defaults count=3,names=nobody
func (p *Provider) WaitInner(count (int), names ([]string)) string { return "" }`,
			file: "provider", want: `"WaitInner": {ParameterNames: []string{"count?=3", "names?"}}`,
		},
		{
			name: "defaults by aliases", declared: `type (
	Count   = int
	Persons = []string
)

// WaitCount has defaults.
//
// +devlore:defaults count=3,names=nobody
func (p *Provider) WaitCount(count Count, names Persons) string { return "" }`,
			file: "provider", want: `"WaitCount": {ParameterNames: []string{"count?=3", "names?"}}`,
		},

		// Returned types.
		{
			name: "returned type", declared: `type Plain struct{}

func (p *Plain) Read(name string) string { return name }

func (p *Provider) OpenPlain() (*Plain, error) { return nil, nil }`,
			file: "plain", want: returned("Plain"),
		},
		{
			name: "returned type by an alias", declared: `type Shown struct{}

type View = Shown

func (s *Shown) Read(name string) string { return name }

func (p *Provider) OpenShown() (*View, error) { return nil, nil }`,
			file: "shown", want: returned("Shown"),
		},
		{
			name: "returned type by an alias in parentheses", declared: `type Inner struct{}

type Outer = (Inner)

func (i *Inner) Read(name string) string { return name }

func (p *Provider) OpenInner() ((*(Outer)), error) { return nil, nil }`,
			file: "inner", want: returned("Inner"),
		},
		{
			name: "returned type by an alias of an alias of a pointer", declared: `type Target struct{}

type Handle = Pointer

type Pointer = *Target

func (t *Target) Read(name string) string { return name }

func (p *Provider) OpenTarget() (Handle, error) { return nil, nil }`,
			file: "target", want: returned("Target"),
		},
		{
			name: "returned type by an alias with a type parameter", declared: `type Single struct{}

type Many[T any] = Single

func (s *Single) Read(name string) string { return name }

func (p *Provider) OpenSingle() (*Many[string], error) { return nil, nil }`,
			file: "single", want: returned("Single"),
		},
		{
			name: "returned type with an alias as the receiver", declared: `type Session struct{}

type Receiver = Session

func (r *Receiver) Read(name string) string { return name }

func (p *Provider) OpenSession() (*Session, error) { return nil, nil }`,
			file: "session", want: returned("Session"),
		},
		{
			name: "returned type that Go exports by an alias alone", declared: `type hidden struct{}

type Exported = hidden

func (h *hidden) Read(name string) string { return name }

func (p *Provider) OpenHidden() (*hidden, error) { return nil, nil }`,
			file: "exported", want: returned("Exported"),
		},
	}

	files := map[string]string{
		"formatwire/payload.go": "package payload\n\ntype Value struct{}\n",
		"sample/provider.go":    strings.Replace(sampleProvider(""), "\top.ProviderBase\n", "\tBase\n", 1),
	}
	for i, c := range cases {
		files[fmt.Sprintf("sample/case%02d.go", i)] = sampleFile(c.imports, c.declared)
	}
	module := sampleModule(t)
	if err := generateSample(t, module, files); err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			if got := announcement(t, module, c.file); !strings.Contains(got, c.want) {
				t.Errorf("the announcement lacks %s:\n%s", c.want, got)
			}
		})
	}
}

// TestGenerate_RefusesContextParameter asserts that star refuses a context wherever a caller would have to give it one.
//
// Neither a script nor pkg/op has a context to give. What stands for one is for goast to tell, and its tests have the
// spellings.
func TestGenerate_RefusesContextParameter(t *testing.T) {

	const more, provider, resource = "sample/more.go", "sample/provider.go", "sample/resource.go"
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"method of a provider": {map[string]string{
			provider: sampleProvider(""),
			more: sampleFile(`"context"`, `func (p *Provider) Read(name string, contexts ...context.Context) string {
	return ""
}`),
		}, "Provider.Read"},
		"method of a returned type, with a context by another name": {map[string]string{
			provider: sampleProvider(""),
			more: sampleFile(`"context"`, `type Input context.Context

type Session struct{}

type View = Session

func (s *Session) Read(input Input) string { return "" }

func (p *Provider) Open() (*View, error) { return nil, nil }`),
		}, "Session.Read"},
		"method of a provider's resource that star doesn't announce": {map[string]string{
			provider: sampleProvider(""), resource: sampleResource("Resource"),
			more: sampleFile(`"context"`, `func (r *resource) Touch(ctx context.Context) error { return nil }`),
		}, "Resource.Touch"},
		"parameter without a name in a resource without a provider": {map[string]string{
			resource: sampleResource("Resource"),
			more: sampleFile(`"context"`, `func (r *resource) Read(_ context.Context) (string, error) {
	return "", nil
}`),
		}, "Resource.Read"},
	} {
		t.Run(name, func(t *testing.T) { refuseSample(t, c.files, c.want+" takes a context.Context") })
	}
}

// TestGenerate_RefusesDifferenceBetweenSystems asserts that a provider needs the same announcement on every system.
//
// The generated code is the same everywhere. So a method for one system alone would break the build of the others.
func TestGenerate_RefusesDifferenceBetweenSystems(t *testing.T) {

	const wave = "package sample\n\n// Wave waves.\nfunc (p *Provider) Wave() string { return \"\" }\n"
	files := map[string]string{"sample/provider.go": sampleProvider(""), "sample/wave_windows.go": wave}
	t.Run("a method for Windows alone", func(t *testing.T) {

		refuseSample(t, files, "gen/provider.gen.go", " on windows/amd64, windows/arm64 than on darwin/amd64, ")
	})

	// Every system has one of the first two files, and every processor has the feature that the third one asks for.
	files["sample/wave_unix.go"] = "//go:build unix\n\n" + wave
	files["sample/level.go"] = "//go:build !amd64 || amd64.v1\n\n" + strings.ReplaceAll(wave, "Wave", "Level")
	t.Run("the same methods for each system", func(t *testing.T) {

		module := sampleModule(t)
		if err := generateSample(t, module, files); err != nil {
			t.Fatalf("generate: %v", err)
		}
		for _, want := range []string{`"Level": {`, `"Wave": {`} {
			if got := announcement(t, module, "provider"); !strings.Contains(got, want) {
				t.Errorf("the announcement lacks %s:\n%s", want, got)
			}
		}
	})
}

// TestGenerate_RefusesWhatGoCannotCompile asserts that star names every mistake in what it would write.
//
// The names of the actions go into the provider's own package, so nothing else there can have one of them. The
// announcements call the constructors, and a resource's has to give something that is a resource.
func TestGenerate_RefusesWhatGoCannotCompile(t *testing.T) {

	refuseSample(t, map[string]string{
		"sample/more.go": sampleFile("", `func Greet() {}

const First, Call = 1, 2

type List struct{}

var Wait = 3

func (p *Provider) Call() string { return "" }

func (p *Provider) List() string { return "" }

func (p *Provider) Wait() string { return "" }`),
		"sample/provider.go": strings.Replace(sampleProvider(""), "func NewProvider(", "func newProvider(", 1),
		"sample/resource.go": strings.Replace(sampleResource("Resource"),
			"(Resource, error) { return nil, nil }", `(string, error) { return "", nil }`, 1),
	}, "Greet redeclared in this block", "Call redeclared in this block", "List redeclared in this block",
		"Wait redeclared in this block", "undefined: provider.NewProvider", "string does not implement op.Resource")
}

// TestGenerate_RefusesWhatNobodyCanUse asserts that star announces nothing that a caller couldn't reach, or pkg/op use.
func TestGenerate_RefusesWhatNobodyCanUse(t *testing.T) {

	provider, resource := sampleProvider(""), sampleResource("Resource")
	for _, c := range []struct{ name, source, imports, more, want string }{
		{
			name: "returned type that Go doesn't export", source: provider, more: `type session struct{}

func (s *session) Read() string { return "" }

func (p *Provider) Open() *session { return nil }`,
			want: "star can't announce the type session",
		},
		{
			name: "two returned types for one file", source: provider, more: `type URL struct{}

func (u *URL) Read() string { return "" }

type Url struct{}

func (u *Url) Read() string { return "" }

func (p *Provider) First() *URL { return nil }

func (p *Provider) Second() *Url { return nil }`,
			want: "star needs gen/url.gen.go for two types, and Url is the second one",
		},
		{
			name: "returned type whose file Go would leave out", source: provider, more: `type TableWindows struct{}

func (t *TableWindows) Read() string { return "" }

func (p *Provider) Open() *TableWindows { return nil }`,
			want: "Go would leave out gen/table_windows.gen.go on some systems",
		},
		{
			name: "planner with a type parameter", source: provider, imports: framework,
			more: "type GreetPlanner[T any] struct{ op.ActionPlanner }",
			want: "star can't announce the type GreetPlanner",
		},
		{
			name: "method with a type parameter", source: provider,
			more: `func (p *Provider) Read[T any](value T) string { return "" }`,
			want: "Provider.Read has type parameters",
		},
		{
			name: "provider with a type parameter", source: strings.NewReplacer(
				"type Provider struct", "type Provider[T any] struct", "*Provider)", "*Provider[T])",
				"*Provider {", "*Provider[int] {").Replace(provider),
			want: "star can't announce the type Provider",
		},
		{
			name: "provider that is an alias", source: strings.Replace(provider,
				"type Provider struct", "type Provider = provider\n\ntype provider struct", 1),
			want: "Provider is an alias in sample",
		},
		{
			name: "resource that is an alias", source: strings.Replace(resource,
				"type Resource interface", "type Resource = link\n\ntype link interface", 1),
			want: "for a type T that the package itself defines",
		},
		{
			name: "constructor of no type", source: resource, imports: framework,
			more: `func DiscoverLink(environment *op.RuntimeEnvironment, value any) (Resource, error) {
	return nil, nil
}`,
			want: "DiscoverLink takes what a resource's constructor takes",
		},
		{
			name: "constructor without an error", source: strings.Replace(resource,
				"(Resource, error) { return nil, nil }", "Resource { return nil }", 1),
			want: "DiscoverResource takes what a resource's constructor takes",
		},
		{
			name: "resource that is a struct", source: sampleFile(framework, `type Resource struct{ op.ResourceBase }

func (r *Resource) Read(name string) string { return name }

func DiscoverResource(environment *op.RuntimeEnvironment, value any) (*Resource, error) { return nil, nil }`),
			want: "star can't find the struct behind the resource Resource: ",
		},
		{
			name: "resource whose struct has another name", source: strings.NewReplacer(
				"type resource struct", "type link struct", "*resource)", "*link)").Replace(resource),
			want: "star can't find the struct behind the resource Resource: ",
		},
		{
			name: "action that needs the activation record and doesn't take it", source: provider,
			imports: "engine " + framework,
			more: `func (p *Provider) Remove(name string) (string, *engine.RecoveryStack, error) {
	return name, nil, nil
}`,
			want: "compensable action Provider.Remove must take *op.ActivationRecord first",
		},
		{
			name: "action that changes something and claims to be deterministic", source: provider, imports: framework,
			more: `type Stack = op.RecoveryStack

// Remove changes something, whatever it claims.
//
// +devlore:claim=deterministic
func (p *Provider) Remove(activation *op.ActivationRecord) (string, *Stack, error) { return "", nil, nil }`,
			want: "method Remove: claims deterministic",
		},
	} {
		t.Run(c.name, func(t *testing.T) {

			refuseSample(t, map[string]string{
				"sample/more.go": sampleFile(c.imports, c.more), "sample/sample.go": c.source,
			}, c.want)
		})
	}
}

// TestGenerate_RepairsBrokenGeneratedFile asserts that an error in a file of star's own doesn't stop star.
//
// A run that somebody ends halfway leaves such a file, and so does a merge with a conflict.
func TestGenerate_RepairsBrokenGeneratedFile(t *testing.T) {

	const names, announced = "sample/action_names.gen.go", "sample/gen/provider.gen.go"
	const tested = "sample/gen/receiver_type.gen_test.go"
	module := sampleModule(t)
	if err := generateSample(t, module, map[string]string{"sample/provider.go": sampleProvider("")}); err != nil {
		t.Fatalf("generate: %v", err)
	}

	want := sampleTexts(t, module)
	conflict := func(name string) string {
		return strings.Replace(want[name], "package sample", "<<<<<<< ours\npackage sample", 1)
	}
	half := func(name string) string { return want[name][:len(want[name])/2] }
	for _, broken := range []map[string]string{
		{names: "", announced: conflict(announced), tested: half(tested)},
		{names: conflict(names), announced: half(announced), tested: ""},
		{names: half(names), announced: "", tested: conflict(tested)},
	} {
		if err := generateSample(t, module, broken); err != nil {
			t.Errorf("generate: %v", err)
		}
		if got := sampleTexts(t, module); !maps.Equal(got, want) {
			t.Errorf("after %q, the module holds\n%v, want\n%v", broken, got, want)
		}
	}
}

// TestGenerate_ReplacesOnlyItsOwn asserts that star changes nothing when it needs the names of other programs' files.
func TestGenerate_ReplacesOnlyItsOwn(t *testing.T) {

	const schema = "// Code generated by schema-gen; DO NOT EDIT.\n\n"
	const constant = "package sample\n\nconst SchemaVersion = 7\n"
	others := map[string]string{
		"sample/action_names.gen.go":           schema + constant,
		"sample/gen/action.gen_test.go":        constant,
		"sample/gen/provider.gen.go":           constant,
		"sample/gen/receiver_type.gen_test.go": schema + "package broken {",
		"sample/gen/session.gen.go":            schema + constant,
	}
	files := maps.Clone(others)
	files["sample/provider.go"] = sampleProvider("")
	files["sample/session.go"] = sampleFile("", `type Session struct{}

func (s *Session) Read() string { return "" }

func (p *Provider) Open() *Session { return nil }`)
	refuseSample(t, files, append(slices.Sorted(maps.Keys(others)),
		"these files lack star's mark, and star needs their names: ")...)
}

// TestGenerate_StopsAtAnotherGeneratorsMistake asserts that a broken file of another generator is a mistake, too.
//
// The provider can be in that file. So star can't tell whether it is gone, not even when the file is empty. A file of
// star's own looks like another generator's when a merge conflict above its mark hides the mark.
func TestGenerate_StopsAtAnotherGeneratorsMistake(t *testing.T) {

	broken := "// Code generated by schema-gen; DO NOT EDIT.\n\n" + sampleProvider("") + "\nfunc broken( {\n"
	for name, c := range map[string]struct{ file, text string }{
		"broken file": {"schema.gen.go", broken},
		"empty file":  {"schema.gen.go", ""},
		"hidden mark": {"action_names.gen.go", "<<<<<<< ours\n" + obsolete},
	} {
		t.Run(name, func(t *testing.T) {

			refuseSample(t, map[string]string{
				"sample/" + c.file: c.text, "sample/resource.go": sampleResource("Resource"),
			}, filepath.Join("sample", c.file)+":")
		})
	}
}

// TestGenerate_StopsAtMistake asserts that star changes nothing for a package that is broken or incomplete.
//
// What such a package declares can't be told from what somebody deleted. The error names the place.
func TestGenerate_StopsAtMistake(t *testing.T) {

	const broken = "package sample\n\nfunc broken( {\n"
	provider, resource := sampleProvider(""), sampleResource("Resource")
	declared, methods, _ := strings.Cut(provider, "// Greet ")
	for name, c := range map[string]struct{ provider, resource, want string }{
		"syntax error in the provider": {broken, resource, filepath.Join("sample", "provider.go") + ":3:14: "},
		"syntax error beside it":       {provider, broken, filepath.Join("sample", "resource.go") + ":3:14: "},
		"provider without methods":     {declared, resource, "the Provider struct in sample has no methods"},
		"methods without a provider":   {"package sample\n\n// Greet " + methods, resource, "undefined: Provider"},
		"provider without its base": {
			strings.Replace(provider, "\top.ProviderBase\n", "", 1), resource,
			"Provider struct must embed op.ProviderBase",
		},
	} {
		t.Run(name, func(t *testing.T) {

			refuseSample(t, map[string]string{
				"sample/provider.go": c.provider, "sample/resource.go": c.resource,
			}, c.want)
		})
	}
}
