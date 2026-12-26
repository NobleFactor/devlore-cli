// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// region HELPER FUNCTIONS

// loadInto reads the packages example.com/text and example.com/name for a module that imports both.
//
// Parameters:
//   - `t`: the test, which ends when one of them can't be read.
//   - `module`: the module's folder.
//
// Returns:
//   - `text`: the package example.com/text, which imports the other one.
//   - `name`: the package example.com/name.
func loadInto(t *testing.T, module string) (text, name *types.Package) {

	t.Helper()

	files, err := readFiles([]string{filepath.Join(module, "sample.go")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := loader{system: "linux/arm64"}
	if _, err := l.list(module, files); err != nil {
		t.Fatal(err)
	}
	if text, err = l.load("example.com/text"); err != nil {
		t.Fatal(err)
	}
	if name, err = l.load("example.com/name"); err != nil {
		t.Fatal(err)
	}
	return text, name
}

// endregion

// --- load ---

// TestLoad_EndsInCircle proves that packages that import each other don't keep the loader busy for good.
//
// Go refuses to compile them, and says so by itself. The type that a declaration names is known all the same.
func TestLoad_EndsInCircle(t *testing.T) {

	build := buildOf(t, map[string]string{
		"first/a.go":  "package first\n\nimport \"example.com/sample/second\"\n\ntype Name struct{ second.Name }\n",
		"second/a.go": "package second\n\nimport \"example.com/sample/first\"\n\ntype Name struct{ *first.Name }\n",
		"sample.go":   "package sample\n\nimport \"example.com/sample/first\"\n\nfunc Read(name first.Name) {}\n",
	})
	want := []string{"Read(name example.com/sample/first.Name) "}
	if got := describeFunctions(build.Functions); !slices.Equal(got, want) {
		t.Errorf("the functions are %q, want %q", got, want)
	}
}

// TestLoad_SharesPackagesOfOtherModules proves that loaders share a package as long as all that it imports is the same.
//
// Two modules can ask for two versions of one package. Go takes the types of the two for different ones, so a package
// that imports it can't serve both modules.
func TestLoad_SharesPackagesOfOtherModules(t *testing.T) {

	root := t.TempDir()
	const sample = "package sample\n\nimport (\n\t_ \"example.com/name\"\n\t_ \"example.com/text\"\n)\n"
	const versions = "\n\ngo 1.27\n\nrequire (\n\texample.com/name v0.0.0\n\texample.com/text v0.0.0\n)\n\n" +
		"replace example.com/text => ../text\n\nreplace example.com/name => ../"
	for name, text := range map[string]string{
		"one/go.mod":     "module example.com/one" + versions + "first\n",
		"one/sample.go":  sample,
		"two/go.mod":     "module example.com/two" + versions + "second\n",
		"two/sample.go":  sample,
		"first/go.mod":   "module example.com/name\n\ngo 1.27\n",
		"first/name.go":  "package name\n\ntype Name struct{}\n",
		"second/go.mod":  "module example.com/name\n\ngo 1.27\n",
		"second/name.go": "package name\n\ntype Name struct{}\n",
		"text/go.mod":    "module example.com/text\n\ngo 1.27\n\nrequire example.com/name v0.0.0\n",
		"text/text.go":   "package text\n\nimport \"example.com/name\"\n\nvar Name name.Name\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	text, name := loadInto(t, filepath.Join(root, "one"))
	if again, _ := loadInto(t, filepath.Join(root, "one")); again != text {
		t.Error("a second loader for the same module read example.com/text again")
	}
	otherText, otherName := loadInto(t, filepath.Join(root, "two"))
	if name == otherName || text == otherText {
		t.Error("two modules with different versions of example.com/name share a package")
	}
	for _, c := range []struct{ text, name *types.Package }{{text, name}, {otherText, otherName}} {
		if got, want := c.text.Scope().Lookup("Name").Type(), c.name.Scope().Lookup("Name").Type(); got != want {
			t.Errorf("the variable in example.com/text has the type %v of another example.com/name", got)
		}
	}
}

// --- files ---

// TestFiles_ReadsWhatIsThere proves that a mistake in one file of an imported package hides nothing else in it.
//
// The one file has a syntax error and the other is missing. Go reports both when it compiles the package.
func TestFiles_ReadsWhatIsThere(t *testing.T) {

	broken := map[string]string{"broken.go": "package sample\n\nvar = 1\n\ntype Name struct{}\n"}
	listed := listedPackage{Dir: writePackage(t, broken)}
	files := listed.files([]string{"missing.go", "broken.go"})
	if len(files) != 1 || files[0].Name.Name != "sample" {
		t.Fatalf("read %d files, want the one of the package sample", len(files))
	}

	found := false
	ast.Inspect(files[0], func(node ast.Node) bool {
		declared, ok := node.(*ast.TypeSpec)
		found = found || ok && declared.Name.Name == "Name"
		return true
	})
	if !found {
		t.Error("the type behind the syntax error is missing")
	}
}
