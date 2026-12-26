// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/star/provider/goast/gosource"
)

// framework is the import path of pkg/op in these tests.
const framework = "example.com/module/pkg/op"

// region HELPER FUNCTIONS

// announcing lists the folders of a tree that announce a package.
//
// Parameters:
//   - `t`: the test, which ends when a file can't be written.
//   - `files`: the text of each file, by its path in the tree.
//
// Returns:
//   - `[]string`: the folders' paths in the tree, with slashes.
//   - `error`: what findAnnouncingPackages failed with.
func announcing(t *testing.T, files map[string]string) ([]string, error) {

	t.Helper()

	root := t.TempDir()
	for name, text := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	output := filepath.Join(root, "inventory", "inventory.gen.go")
	folders, err := findAnnouncingPackages([]string{root}, output, framework)
	for i, folder := range folders {
		name, relErr := filepath.Rel(root, folder)
		if relErr != nil {
			t.Fatal(relErr)
		}
		folders[i] = filepath.ToSlash(name)
	}
	return folders, err
}

// endregion

// --- findAnnouncingPackages ---

// TestFindAnnouncingPackages_FollowsStartUp proves that a package counts when it can announce itself at a start.
//
// Naming a function that announces isn't enough, because Go calls none for it. A listed package that never announces
// itself can break the build: Go refuses a package that imports the inventory and stands in it.
func TestFindAnnouncingPackages_FollowsStartUp(t *testing.T) {

	const register = "func register() any { op.AnnounceProvider(nil); return nil }"
	const kind = "type kind struct{}\n\nfunc (kind) register() { op.AnnounceProvider(nil) }"
	var want []string
	files := map[string]string{}
	for name, c := range map[string]struct {
		body     string
		announce bool
	}{
		// The package's variables get their values first, then Go runs the package's init functions.
		"call_in_conversion": {"var _ = any(register())\n\n" + register, true},
		"call_in_group":      {"var _, _ = 1, register()\n\n" + register, true},
		"call_in_value":      {"var _ = register()\n\n" + register, true},
		"call_of_literal":    {"var _ = func() any { op.AnnounceProvider(nil); return nil }()", true},
		"call_of_two_values": {"var a, b = both()\n\nfunc both() (any, any) { return op.AnnounceProvider, nil }", true},
		"second_init":        {"func init() {}\n\nfunc init() { register() }\n\n" + register, true},

		// A call can go through any name of the package's own.
		"through_alias":     {"func init() { other{}.register() }\n\ntype other = kind\n\n" + kind, true},
		"through_embedded":  {"func init() { elsewhere.Run(outer{}) }\n\ntype outer struct{ kind }\n\n" + kind, true},
		"through_embedding": {"func init() { outer{}.register() }\n\ntype outer struct{ kind }\n\n" + kind, true},
		"through_field": {"func init() { all[0].run() }\n\n" +
			"var all = []struct{ run func() any }{{register}}\n\n" + register, true},
		"through_functions": {"func init() { first() }\n\nfunc first() { second() }\n\n" +
			"func second() { register() }\n\n" + register, true},
		"through_generic": {"func init() { run[kind]() }\n\n" +
			"func run[T interface{ register() }]() { var t T; t.register() }\n\n" + kind, true},
		"through_interface": {"func init() { var r interface{ register() } = kind{}; r.register() }\n\n" + kind, true},
		"through_local":     {"func init() { f := op.AnnounceProvider; f(nil) }", true},
		"through_locals":    {"func init() { f := op.AnnounceProvider; g := func() { f(nil) }; g() }", true},
		"through_method":    {"func init() { new(kind).register() }\n\n" + kind, true},
		"through_result": {"func init() { chosen()(nil) }\n\n" +
			"func chosen() func(any) { return op.AnnounceProvider }", true},
		"through_setter": {"var f func(any)\n\nfunc init() { set(); f(nil) }\n\n" +
			"func set() { f = op.AnnounceProvider }", true},
		"through_shared_type": {"var one = kind{}\n\nfunc init() { elsewhere.Run(one) }\n\n" + kind, true},

		// Another package may call what it gets.
		"handed_in_literal": {"func init() { elsewhere.Run(func() { op.AnnounceProvider(nil) }) }", true},
		"handed_on":         {"func init() { elsewhere.Run(op.AnnounceProvider) }", true},
		"handed_to_field":   {"func init() { elsewhere.Hook = op.AnnounceProvider }", true},

		// Nothing calls these.
		"dropped":           {"var _ = op.AnnounceProvider", false},
		"dropped_beside":    {"func init() { _, n := op.AnnounceProvider, 1; println(n) }", false},
		"dropped_converted": {"type f func(any)\n\nvar _ = f(op.AnnounceProvider)", false},
		"dropped_in_group":  {"var _, _ = op.AnnounceProvider, elsewhere.New()", false},
		"dropped_in_init":   {"func init() { _ = op.AnnounceProvider }", false},
		"dropped_in_list": {"var _ = append([]any{op.AnnounceProvider}, func() { register() })\n\n" +
			register, false},
		"dropped_later":     {"func init() { f := op.AnnounceProvider; _ = f }", false},
		"dropped_with_type": {"func init() { var _ any = op.AnnounceProvider }", false},
		"guarded_type":      {"var _ interface{ register() } = (*kind)(nil)\n\n" + kind, false},
		"unused_function":   {register, false},
		"unused_local_type": {"func init() { type local struct{ kind } }\n\n" + kind, false},
		"unused_method":     {"func init() {}\n\n" + kind, false},
		"unused_variable":   {"var f = op.AnnounceProvider\n\nfunc run() { f(nil) }", false},
	} {
		files[name+"/a.go"] = "package sample\n\nimport (\n\t\"example.com/elsewhere\"\n\t\"" + framework +
			"\"\n)\n\n" + c.body + "\n"
		if c.announce {
			want = append(want, name)
		}
	}

	// The call and what leads to it can be in two files.
	files["two_files/a.go"] = "package sample\n\nfunc init() { register() }\n"
	files["two_files/b.go"] = "package sample\n\nimport \"" + framework + "\"\n\n" + register + "\n"
	want = append(want, "two_files")

	got, err := announcing(t, files)
	slices.Sort(want)
	for _, name := range slices.Concat(got, want) {
		if slices.Contains(got, name) != slices.Contains(want, name) {
			t.Errorf("%s: found is %t, want %t", name, slices.Contains(got, name), slices.Contains(want, name))
		}
	}
	if err != nil {
		t.Error(err)
	}
}

// TestFindAnnouncingPackages_KnowsEveryName proves that a package counts by whatever name it calls pkg/op.
//
// The names of the functions say nothing by themselves, because a package can use them for something else.
func TestFindAnnouncingPackages_KnowsEveryName(t *testing.T) {

	const quoted = `"` + framework + `"`
	const announce = "func init() { op.AnnounceProvider(nil) }"
	source := func(imported, body string) string {
		return "package sample\n\nimport " + imported + "\n\n" + body + "\n"
	}
	got, err := announcing(t, map[string]string{
		// These announce a package.
		"by_argument/a.go": source(quoted, "func init() { elsewhere([]any{unknown{op.AnnounceProvider}}) }"),
		"by_dot/a.go":      source(". "+quoted, "func init() { AnnounceProvider(nil) }"),
		"by_name/a.go":     source("framework "+quoted, "func init() { framework.AnnounceResource(nil) }"),
		"by_quotes/a.go":   source("`"+framework+"`", announce),
		"by_variable/a.go": source(quoted, "var announce = (op.AnnounceProvider)\n\nfunc init() { announce(nil) }"),
		"plain/a.go":       source(quoted, announce),
		"plain/go.mod/a":   "This folder makes no module.",
		"plain/b.go":       source(quoted, "func init() { op.AnnounceResource(nil) }"),

		// These don't.
		"another_op/a.go":  source(`"example.com/other/op"`, announce),
		"another_use/a.go": source(quoted, "func init() { op.Announced(nil) }"),
		"comment/a.go":     source(quoted, "// op.AnnounceProvider(nil)\nconst quote = `op.AnnounceProvider`"),
		"own_field/a.go": source(". "+quoted, "type T struct{ AnnounceProvider bool }\n\n"+
			"var _ = T{AnnounceProvider: true}"),
		"own_function/a.go": source("_ "+quoted, "func AnnounceProvider() {}\n\nfunc init() { AnnounceProvider() }"),
		"own_method/a.go": source(". "+quoted, "type T struct{}\n\nfunc (T) AnnounceProvider() {}\n\n"+
			"func init() { T{}.AnnounceProvider() }"),
		"own_variable/a.go": source(quoted, "type T struct{ AnnounceProvider func() }\n\n"+
			"func f(op T) { op.AnnounceProvider() }\n\nfunc init() { f(T{func() {}}) }"),

		// Go builds no package from these, or none that another package can import.
		"hidden/_a.go":      source(quoted, announce),
		"module/a.go":       source(quoted, announce),
		"module/go.mod":     "module example.com/another\n",
		"plain/.old/a.go":   source(quoted, announce),
		"plain/_old/a.go":   source(quoted, announce),
		"program/a.go":      strings.Replace(source(quoted, announce), "package sample", "package main", 1),
		"tagged/a.go":       "//go:build ignore\n\n" + source(quoted, announce),
		"tested/a_test.go":  source(quoted, announce),
		"tool/a.go":         "package sample\n",
		"tool/generator.go": "//go:build ignore\n\npackage main\n\nimport " + quoted + "\n\n" + announce + "\n",

		"plain/testdata/a.go": "package broken {",
		"vendor/another/a.go": source(quoted, announce),
	})

	want := []string{"by_argument", "by_dot", "by_name", "by_quotes", "by_variable", "plain"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("found %v with the error %v, want %v", got, err, want)
	}
}

// TestFindAnnouncingPackages_LeavesOutLostProvider proves that star's code doesn't count once its provider is gone.
//
// What a person or another generator wrote always counts.
func TestFindAnnouncingPackages_LeavesOutLostProvider(t *testing.T) {

	const other = "// Code generated by schema-gen; DO NOT EDIT.\n\n"
	const star = gosource.StarMark + "\n\n"
	const announces = "package gen\n\nimport \"" + framework + "\"\n\nfunc init() { op.AnnounceProvider(nil) }\n"
	got, err := announcing(t, map[string]string{
		"by_hand/gen/announce.go":     announces,
		"foreign/gen/schema.gen.go":   other + announces,
		"kept/gen/provider.gen.go":    star + announces,
		"kept/provider.go":            "package kept\n",
		"moved/gen/provider.gen.go":   star + announces,
		"moved/schema.gen.go":         other + "package moved\n",
		"other/announce/other.gen.go": star + announces,

		"lost/action_names.gen.go":     star + "package lost\n",
		"lost/gen/provider.gen.go":     star + announces,
		"lost/provider_test.go":        "package lost\n",
		"lost/tool.go":                 "//go:build ignore\n\npackage main\n",
		"lost_broken/gen/thing.gen.go": star + "package gen {\n",
		"lost_wholly/gen/thing.gen.go": star + announces,
	})

	want := []string{"by_hand/gen", "foreign/gen", "kept/gen", "moved/gen", "other/announce"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("found %v with the error %v, want %v", got, err, want)
	}
}

// TestFindAnnouncingPackages_StopsAtUnreadableCode proves that no package gets lost because of an error in its code.
//
// It names each error, also when it has found out about the package before. The inventory itself may have an error,
// because the program writes that file again.
func TestFindAnnouncingPackages_StopsAtUnreadableCode(t *testing.T) {

	const announces = "package sample\n\nimport \"" + framework + "\"\n\nfunc init() { op.AnnounceProvider(nil) }\n"
	const broken = "package sample\n\nfunc init( {\n"
	for name, c := range map[string]struct{ text, beside, want string }{
		"command/z.go":               {strings.Replace(broken, "sample", "main", 1), "package main\n", ":3:12: "},
		"provider/gen/empty.gen.go":  {"", announces, ":1:1: "},
		"provider/gen/marked.gen.go": {gosource.StarMark + "\n\n" + broken, announces, ":5:12: "},
		"provider/z.go":              {broken, announces, ":3:12: "},
		"provider/z_windows.go":      {broken, announces, ":3:12: "},
	} {
		beside := filepath.ToSlash(filepath.Dir(name)) + "/a.go"
		got, err := announcing(t, map[string]string{
			"provider/provider.go": "package sample\n",
			beside:                 c.beside,
			name:                   c.text,
		})
		if want := filepath.FromSlash(name) + c.want; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("found %v with the error %v, want an error with %q", got, err, want)
		}
	}

	if got, err := announcing(t, map[string]string{"inventory/inventory.gen.go": broken}); err != nil || len(got) > 0 {
		t.Errorf("with a broken inventory, found %v with the error %v, want neither", got, err)
	}

	missing := filepath.Join(t.TempDir(), "missing")
	if got, err := findAnnouncingPackages([]string{missing}, "", framework); err == nil {
		t.Errorf("in a folder that isn't there, found %v without an error", got)
	}
}
