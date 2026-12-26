// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package gosource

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

// describe writes builds in short, with the files' names instead of their paths.
//
// Parameters:
//   - `builds`: the builds.
//
// Returns:
//   - `[]string`: a line for each build, as in `linux/amd64 linux/arm64: package sample of a.go b.go`.
func describe(builds []Build) []string {

	var lines []string
	for _, build := range builds {
		var names []string
		for _, file := range build.Files {
			names = append(names, filepath.Base(file))
		}
		lines = append(lines, strings.Join(build.Systems, " ")+": package "+build.Name+" of "+strings.Join(names, " "))
	}
	return lines
}

// filesByReader names the files that a Reader finds in folders.
//
// Parameters:
//   - `t`: the test, which ends when the Reader fails.
//   - `folders`: the folders.
//
// Returns:
//   - `map[string]string`: the names of the files, by a system and a folder. Those without any files aren't in it.
func filesByReader(t *testing.T, folders []string) map[string]string {

	t.Helper()

	files := map[string]string{}
	reader := Reader{Folder: folders[0]}
	for _, folder := range folders {
		builds, err := reader.Builds(folder, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, build := range builds {
			var names []string
			for _, file := range build.Files {
				names = append(names, filepath.Base(file))
			}
			for _, system := range build.Systems {
				if len(names) > 0 {
					files[system+" "+folder] = strings.Join(names, " ")
				}
			}
		}
	}
	return files
}

// filesOfGo names the files that the go command compiles for the packages of a module.
//
// Parameters:
//   - `t`: the test, which ends when the command fails.
//   - `root`: the module's folder.
//
// Returns:
//   - `map[string]string`: the names of the files, as filesByReader has them.
//   - `[]string`: the packages' folders.
func filesOfGo(t *testing.T, root string) (files map[string]string, folders []string) {

	t.Helper()

	files = map[string]string{}
	seen := map[string]bool{}
	for _, system := range systems {
		found, err := List(root, system, "-e", "-find", "-f", `{{.Dir}};{{join .GoFiles " "}}`, "./...")
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(found)) {
			folder, names, _ := strings.Cut(strings.TrimSpace(line), ";")
			seen[folder] = true
			if names != "" {
				files[system+" "+folder] = names
			}
		}
	}
	return files, slices.Sorted(maps.Keys(seen))
}

// writeFolder writes files into a folder of their own.
//
// Parameters:
//   - `t`: the test, which ends when a file can't be written.
//   - `files`: the text of each file, by its path in the folder.
//
// Returns:
//   - `string`: the folder.
func writeFolder(t *testing.T, files map[string]string) string {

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

// TestBuilds_AgreesWithGo proves that Builds finds the files that the go command compiles, on every system.
//
// It compares the two for each package of this repository, and for one whose files name the tags that Go sets by
// itself. Those depend on the environment, as the build does.
func TestBuilds_AgreesWithGo(t *testing.T) {

	tagged := map[string]string{"go.mod": "module example.com/tagged\n\ngo 1.27\n", "sample.go": "package sample\n"}
	for i, constraint := range []string{
		"!amd64 || amd64.v1", "amd64.v3", "arm64.v8.0", "arm64.v9.0", "goexperiment.dwarf5", "!goexperiment.dwarf5",
		"gc", "gccgo", "go1.27", "go1.99", "integration", "!unix",
	} {
		tagged[fmt.Sprintf("tag%02d.go", i)] = "//go:build " + constraint + "\n\npackage sample\n"
	}
	module := writeFolder(t, tagged)

	compare := func(root string) {
		want, folders := filesOfGo(t, root)
		if got := filesByReader(t, folders); !maps.Equal(got, want) || len(want) == 0 {
			for key := range want {
				if got[key] != want[key] {
					t.Errorf("for %s, found %q, want %q", key, got[key], want[key])
				}
			}
			t.Errorf("in %s, found the files of %d packages, want those of %d", root, len(got), len(want))
		}
	}
	compare(filepath.Join("..", "..", "..", "..", ".."))
	compare(module)
	t.Setenv("GOAMD64", "v3")
	t.Setenv("GOFLAGS", "-tags=integration")
	compare(module)
}

// TestBuilds_HasOneForEachSetOfFiles proves that systems share a build only when Go compiles the same files for them.
func TestBuilds_HasOneForEachSetOfFiles(t *testing.T) {

	builds, err := new(Reader).Builds(writeFolder(t, map[string]string{
		"all.go":            "package sample\n",
		"fast_arm64.go":     "package sample\n",
		"names_unix.go":     "//go:build unix\n\npackage sample\n",
		"names_windows.go":  "package sample\n",
		"slow.go":           "//go:build !arm64\n\npackage sample\n",
		"wide_plan9.go":     "package sample\n",
		"wide_linux_386.go": "package sample\n",
	}), nil)

	want := []string{
		"darwin/amd64 linux/amd64: package sample of all.go names_unix.go slow.go",
		"darwin/arm64 linux/arm64: package sample of all.go fast_arm64.go names_unix.go",
		"windows/amd64: package sample of all.go names_windows.go slow.go",
		"windows/arm64: package sample of all.go fast_arm64.go names_windows.go",
	}
	if got := describe(builds); err != nil || !slices.Equal(got, want) {
		t.Errorf("found\n%s\nwith the error %v, want\n%s", strings.Join(got, "\n"), err, strings.Join(want, "\n"))
	}
}

// TestBuilds_AsksGoOnlyForTags proves that a package whose files name no tags needs no go command.
func TestBuilds_AsksGoOnlyForTags(t *testing.T) {

	plain := writeFolder(t, map[string]string{"sample.go": "package sample\n"})
	tagged := writeFolder(t, map[string]string{"sample.go": "//go:build !ignore\n\npackage sample\n"})
	t.Setenv("PATH", "")

	if builds, err := new(Reader).Builds(plain, nil); err != nil || len(builds) != 1 {
		t.Errorf("without a go command, found %q with the error %v, want one build", describe(builds), err)
	}
	if builds, err := new(Reader).Builds(tagged, nil); err == nil || !strings.Contains(err.Error(), `"go"`) {
		t.Errorf("without a go command, found %q with the error %v, want one about go", describe(builds), err)
	}
}

// TestBuilds_AsksGoInModule proves that a package gets the settings of the module that it's compiled for.
//
// Another module's go.mod says nothing about them. Go can't even read the one here.
func TestBuilds_AsksGoInModule(t *testing.T) {

	other := writeFolder(t, map[string]string{
		"go.mod": "module\n", "sample.go": "//go:build !ignore\n\npackage sample\n",
	})
	reader := Reader{Folder: writeFolder(t, map[string]string{"go.mod": "module example.com/own\n\ngo 1.27\n"})}
	if builds, err := reader.Builds(other, nil); err != nil || len(builds) != 1 {
		t.Errorf("for its own module, found %q with the error %v, want one build", describe(builds), err)
	}
	reader = Reader{Folder: other}
	if builds, err := reader.Builds(other, nil); err == nil || !strings.Contains(err.Error(), "go.mod:1") {
		t.Errorf("for the other module, found %q with the error %v, want one about go.mod", describe(builds), err)
	}
}

// TestBuilds_LeavesOutWhatGoLeavesOut proves that a file beside a package isn't part of it for being there.
func TestBuilds_LeavesOutWhatGoLeavesOut(t *testing.T) {

	folder := writeFolder(t, map[string]string{
		"sample.go": "package sample\n",

		".hidden.go":      "package sample {",
		"_old.go":         "package sample {",
		"child/child.go":  "package child {",
		"native.go":       "package sample\n\nimport \"C\"\n",
		"notes.txt":       "package sample {",
		"pages.go":        "package documentation\n",
		"sample_test.go":  "",
		"tool.go":         "//go:build ignore\n\npackage main\n",
		"with_a_tag.go":   "//go:build integration\n\npackage sample\n",
		"with_cgo.go":     "//go:build cgo\n\npackage sample\n",
		"without_name.go": "// Somebody has only begun to write this file.\n",
	})
	leaveOut := func(name string) bool { return name == "without_name.go" }

	builds, err := new(Reader).Builds(folder, leaveOut)
	want := []string{strings.Join(systems, " ") + ": package sample of sample.go"}
	if got := describe(builds); err != nil || !slices.Equal(got, want) {
		t.Errorf("found %q with the error %v, want %q", got, err, want)
	}

	builds, err = new(Reader).Builds(folder, func(name string) bool { return leaveOut(name) || name == "sample.go" })
	want = []string{strings.Join(systems, " ") + ": package sample of "}
	if got := describe(builds); err != nil || !slices.Equal(got, want) {
		t.Errorf("without its only file, found %q with the error %v, want %q", got, err, want)
	}
}

// TestBuilds_RefusesUnclearPackage proves that Builds makes no guess when it can't tell what the package is.
func TestBuilds_RefusesUnclearPackage(t *testing.T) {

	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"file cut short": {map[string]string{"sample.go": "// A comment.\n"}, "sample.go"},
		"empty file":     {map[string]string{"sample.go": ""}, "sample.go"},
		"broken import":  {map[string]string{"sample.go": "package sample\n\nimport os\n"}, "sample.go:3:10"},
		"merge conflict": {map[string]string{"sample.go": "<<<<<<< ours\npackage sample\n"}, "sample.go:1:1"},
		"program beside": {map[string]string{"sample.go": "package sample\n", "tool.go": "package main\n"}, "tool.go"},
		"on Windows":     {map[string]string{"a_windows.go": "package a\n", "b.go": "package b\n"}, "a_windows.go"},
	} {
		builds, err := new(Reader).Builds(writeFolder(t, c.files), nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: found %q with the error %v, want an error about %s", name, describe(builds), err, c.want)
		}
	}

	if builds, err := new(Reader).Builds(filepath.Join(t.TempDir(), "missing"), nil); err == nil {
		t.Errorf("in a folder that isn't there, found %q without an error", describe(builds))
	}
}

// --- CompilesEverywhere ---

// TestCompilesEverywhere_KnowsEndings proves that Go's own rules decide which end of a name belongs to a system.
func TestCompilesEverywhere_KnowsEndings(t *testing.T) {

	for name, want := range map[string]bool{
		"gen/session.gen.go": true, "gen/test.gen.go": true, "gen/table_unix.gen.go": true,
		"gen/windows.gen.go": true, "gen/windows_table.gen.go": true,
		"gen/table_arm64.gen.go": false, "gen/table_js.gen.go": false, "gen/table_linux_amd64.gen.go": false,
		"gen/table_windows.gen.go": false, "gen/table_windows.gen_test.go": false,
	} {
		if got := CompilesEverywhere(name); got != want {
			t.Errorf("for %s, the answer is %t, want %t", name, got, want)
		}
	}
}

// --- List ---

// TestList_SaysWhyGoFailed proves that an error has the words of the go command.
func TestList_SaysWhyGoFailed(t *testing.T) {

	folder := writeFolder(t, map[string]string{"go.mod": "module\n"})
	if found, err := List(folder, "linux/arm64", "."); err == nil || !strings.Contains(err.Error(), "go.mod:1") {
		t.Errorf("found %q with the error %v, want an error with its place in go.mod", found, err)
	}
}

// --- Mark ---

// TestMark_IsEmptyWithoutHeader proves that a file without any text has no mark, and that a missing one is an error.
func TestMark_IsEmptyWithoutHeader(t *testing.T) {

	folder := writeFolder(t, map[string]string{"empty.go": ""})
	for _, path := range []string{folder, filepath.Join(folder, "empty.go")} {
		if got, err := Mark(path); got != "" || err != nil {
			t.Errorf("%s has the mark %q with the error %v, want neither", path, got, err)
		}
	}
	if got, err := Mark(filepath.Join(folder, "missing.go")); err == nil {
		t.Errorf("a file that isn't there has the mark %q, want an error", got)
	}
}

// TestMark_ReadsHeaderAlone proves that a mark counts only where Go looks for it, before the package clause.
//
// What follows the header can be broken. A run that somebody ends halfway leaves such a file, and so does a merge.
func TestMark_ReadsHeaderAlone(t *testing.T) {

	const other = "// Code generated by schema-gen; DO NOT EDIT."
	for name, c := range map[string]struct{ source, want string }{
		"first line":            {StarMark + "\n\npackage sample\n", StarMark},
		"after a license":       {"// Copyright Somebody.\n\n" + StarMark + "\n\n// More.\npackage sample\n", StarMark},
		"Windows line ends":     {"// Copyright Somebody.\r\n\r\n" + StarMark + "\r\n\r\npackage sample\r\n", StarMark},
		"cut short":             {"// Copyright Somebody.\n\n" + StarMark, StarMark},
		"conflict below it":     {StarMark + "\n\n<<<<<<< ours\npackage sample\n", StarMark},
		"conflict above it":     {"<<<<<<< ours\n" + StarMark + "\n\npackage sample\n", ""},
		"another program":       {other + "\n\npackage sample\n\nconst example = `\n" + StarMark + "\n`\n", other},
		"another program first": {other + "\n" + StarMark + "\n\npackage sample\n", other},
		"after the clause":      {"package sample\n\n" + StarMark + "\n", ""},
		"beside the clause":     {"package sample " + StarMark + "\n", ""},
		"block comment":         {"/*\n" + StarMark + "\n*/\npackage sample\n", ""},
		"part of a line":        {"// See " + StarMark + "\npackage sample\n", ""},
		"no mark":               {"package sample\n", ""},
	} {
		path := filepath.Join(writeFolder(t, map[string]string{"sample.go": c.source}), "sample.go")
		if got, err := Mark(path); err != nil || got != c.want {
			t.Errorf("%s: the mark is %q with the error %v, want %q", name, got, err, c.want)
		}
	}
}

// TestStarMark_HasOneSpelling proves that whoever writes or reads star's mark means the same line.
//
// The templates write it. star's generator and the Makefile look for it.
func TestStarMark_HasOneSpelling(t *testing.T) {

	root := filepath.Join("..", "..", "..", "..", "..")
	generator := filepath.Join(root, "star", "extensions", "com.noblefactor.devlore.Actions")
	templates, err := filepath.Glob(filepath.Join(generator, "templates", "*.template"))
	if err != nil || len(templates) == 0 {
		t.Fatalf("found the templates %v with the error %v", templates, err)
	}

	for _, path := range append(templates,
		filepath.Join(generator, "commands", "generate.star"), filepath.Join(root, "Makefile")) {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Error(err)
			continue
		}
		if !strings.Contains(string(text), StarMark) {
			t.Errorf("%s lacks the line %s", path, StarMark)
		}
	}
}
