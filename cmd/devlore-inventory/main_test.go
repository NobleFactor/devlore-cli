// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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

// TestFindAnnouncingPackages_KnowsEveryName proves that a package counts by whatever name it calls pkg/op.
func TestFindAnnouncingPackages_KnowsEveryName(t *testing.T) {

	const quoted = `"` + framework + `"`
	source := func(imported, body string) string {
		return "package sample\n\nimport " + imported + "\n\n" + body + "\n"
	}
	got, err := announcing(t, map[string]string{
		// These announce a package.
		"by_dot/a.go":      source(". "+quoted, "func init() { AnnounceProvider(nil) }"),
		"by_name/a.go":     source("framework "+quoted, "func init() { framework.AnnounceResource(nil) }"),
		"by_quotes/a.go":   source("`"+framework+"`", "func init() { op.AnnounceProvider(nil) }"),
		"by_variable/a.go": source(quoted, "var announce = (op.AnnounceProvider)\n\nfunc init() { announce(nil) }"),
		"plain/a.go":       source(quoted, "func init() { op.AnnounceProvider(nil) }"),
		"plain/b.go":       source(quoted, "func init() { op.AnnounceResource(nil) }"),

		// These don't.
		"another_op/a.go":     source(`"example.com/other/op"`, "func init() { op.AnnounceProvider(nil) }"),
		"another_use/a.go":    source(quoted, "func init() { op.Announced(nil) }"),
		"by_test/a_test.go":   source(quoted, "func init() { op.AnnounceProvider(nil) }"),
		"comment/a.go":        source(quoted, "// op.AnnounceProvider(nil)\nconst quote = `op.AnnounceProvider`"),
		"own/a.go":            source("_ "+quoted, "func AnnounceProvider() {}\n\nfunc init() { AnnounceProvider() }"),
		"hidden/_a.go":        source(quoted, "func init() { op.AnnounceProvider(nil) }"),
		"plain/_old/a.go":     source(quoted, "func init() { op.AnnounceProvider(nil) }"),
		"plain/testdata/a.go": "package broken {",
	})

	want := []string{"by_dot", "by_name", "by_quotes", "by_variable", "plain"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("found %v with the error %v, want %v", got, err, want)
	}
}

// TestFindAnnouncingPackages_LeavesOutLostProvider proves that generated code doesn't count once its provider is gone.
//
// What somebody wrote by hand always counts.
func TestFindAnnouncingPackages_LeavesOutLostProvider(t *testing.T) {

	const generated = "package gen\n\nimport \"" + framework + "\"\n\nfunc init() { op.AnnounceProvider(nil) }\n"
	got, err := announcing(t, map[string]string{
		"by_hand/gen/announce.go":     generated,
		"kept/gen/provider.gen.go":    generated,
		"kept/provider.go":            "package kept\n",
		"lost/action_names.gen.go":    "package lost\n",
		"lost/gen/provider.gen.go":    generated,
		"lost/provider_test.go":       "package lost\n",
		"other/announce/other.gen.go": generated,
	})

	want := []string{"by_hand/gen", "kept/gen", "other/announce"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("found %v with the error %v, want %v", got, err, want)
	}
}

// TestFindAnnouncingPackages_StopsAtUnreadableCode proves that no package gets lost because of an error in its code.
//
// The inventory itself may have one, because the program writes that file again.
func TestFindAnnouncingPackages_StopsAtUnreadableCode(t *testing.T) {

	const broken = "package broken\n\nfunc init( {\n"
	for _, name := range []string{"provider/provider.go", "provider/gen/provider.gen.go"} {
		got, err := announcing(t, map[string]string{name: broken})
		if want := filepath.FromSlash(name) + ":3:12: "; err == nil || !strings.Contains(err.Error(), want) {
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
