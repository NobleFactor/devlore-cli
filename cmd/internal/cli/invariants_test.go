// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// repositoryRoot is the repository's root, as the tests of this package reach it.
var repositoryRoot = filepath.Join("..", "..", "..")

// inScopeDirs are the packages the convention governs, as paths from the repository's root: the shared package and the
// four programs (10-command-line-interface.md §2). The developer tools -- devlore-docs, devlore-index,
// devlore-inventory -- are not yet in scope and join the walk when they join the suite.
var inScopeDirs = []string{"cmd/internal/cli", "cmd/devlore-test", "cmd/lore", "cmd/star", "cmd/writ"}

// TestNoDirectStdout_IsRedOnTheFixture shows the walk can fail: each file of the fixture numbers its writes in comments,
// and the walk reports those lines, each once, and no other.
func TestNoDirectStdout_IsRedOnTheFixture(t *testing.T) {

	directory := filepath.Join("testdata", "direct_stdout")
	want := numberedLines(t, directory)
	if len(want) != 25 {
		t.Fatalf("the fixture numbers %d mentions, want 25", len(want))
	}

	violations, err := NoDirectStdout(directory, ".")
	if err != nil {
		t.Fatal(err)
	}
	if got := reportedLines(violations); !slices.Equal(got, want) {
		t.Errorf("reported lines %v, want %v:\n%s", got, want, strings.Join(violations, "\n"))
	}
}

// TestNoDirectStdout_InScope is invariant 1 over the real tree. It is committed red: on 2026-09-03 the shared
// package itself has thirteen writes -- config get, list, path, schema and validate print their results,
// man prints its install notes, and self install prints its prompt. Phase 2 of 776-output-enforcement.md
// turns it green.
func TestNoDirectStdout_InScope(t *testing.T) {

	violations, err := NoDirectStdout(repositoryRoot, inScopeDirs...)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Errorf("%d direct writes to stdout in in-scope packages:\n%s", len(violations), strings.Join(violations, "\n"))
	}
}

// TestNoPrivatePipeline_IsRedOnTheFixture shows the walk can fail, in whatever folder an importer is, and that an
// exemption is one path: a longer path that ends the same is reported, and so is a package below the shared one.
func TestNoPrivatePipeline_IsRedOnTheFixture(t *testing.T) {

	root := filepath.Join("testdata", "private_pipeline")
	violations, err := NoPrivatePipeline(root)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, violation := range violations {
		file, _, _ := strings.Cut(filepath.ToSlash(violation), ".go:")
		got = append(got, strings.TrimPrefix(file, filepath.ToSlash(root)+"/"))
	}
	want := []string{
		"bad", "cmd/internal/cli/nested/output", "pkg/op/other", "schema/schema", "tools/cmd/internal/cli/output",
		"tools/pkg/op/runtime_environment",
	}
	if !slices.Equal(got, want) {
		t.Errorf("reported %v, want %v", got, want)
	}
}

// TestNoPrivatePipeline_InScope is invariant 3's source half over the real tree: only cmd/internal/cli
// imports pkg/result. It walks the whole repository, because a library that rendered a result would bypass
// the convention for every program that calls it.
func TestNoPrivatePipeline_InScope(t *testing.T) {

	violations, err := NoPrivatePipeline(repositoryRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Errorf("pkg/result imported outside cmd/internal/cli:\n%s", strings.Join(violations, "\n"))
	}
}

// TestCheckNoOwnOutputFlag_IsRedOnASyntheticTree shows the tree checker can fail, on each shape it guards.
func TestCheckNoOwnOutputFlag_IsRedOnASyntheticTree(t *testing.T) {

	// A private --format under the shared root: the leaf shadows nothing, so cobra lets it through and the
	// checker is what catches it.
	root := sharedRoot()
	own := &cobra.Command{Use: "own", Run: func(*cobra.Command, []string) {}}
	own.Flags().String("format", "", "a private rendering")
	own.Flags().Bool("verbose", false, "a shadow of the root's --verbose; cobra would let it win silently")
	root.AddCommand(own)
	violations := CheckNoOwnOutputFlag(root)
	if !hasPrefix(violations, "probe own binds --format itself") {
		t.Errorf("a private --format passed; got:\n%s", strings.Join(violations, "\n"))
	}
	if !hasPrefix(violations, "probe own redefines --verbose") {
		t.Errorf("a shadowed --verbose passed; got:\n%s", strings.Join(violations, "\n"))
	}

	// A shorthand collision under the shared root would panic in cobra's own merge before any test saw
	// it; the checker reads the flag sets without merging, so it reports the collision instead.
	collide := &cobra.Command{Use: "collide", Run: func(*cobra.Command, []string) {}}
	collide.Flags().StringP("out", "o", "", "a private shorthand")
	root.AddCommand(collide)
	if !hasPrefix(CheckNoOwnOutputFlag(root), "probe collide binds -o as --out, but -o is --output on an ancestor") {
		t.Errorf("a shorthand collision passed; got:\n%s", strings.Join(CheckNoOwnOutputFlag(root), "\n"))
	}

	// A private -o cannot even be built under the shared root: pflag panics on the redefined shorthand when
	// cobra merges the parent's flags, which is a louder guard than this one. Under a bare root the
	// checker reports it, along with the four the leaf does not inherit.
	bare := &cobra.Command{Use: "bare"}
	leaf := &cobra.Command{Use: "leaf", Run: func(*cobra.Command, []string) {}}
	leaf.Flags().StringP("out", "o", "", "a private shorthand")
	bare.AddCommand(leaf)
	violations = CheckNoOwnOutputFlag(bare)
	if !hasPrefix(violations, "bare leaf binds -o itself") {
		t.Errorf("a private -o passed; got:\n%s", strings.Join(violations, "\n"))
	}
	if len(violations) != 5 {
		t.Errorf("expected -o plus the four missing inherits, 5 violations; got %d:\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
}

// TestCheckSharedSetOnRoot_IsRedOnAHandRolledRoot shows the root checker can fail: a root that binds the
// four names with usage text of its own is not on the shared set.
func TestCheckSharedSetOnRoot_IsRedOnAHandRolledRoot(t *testing.T) {

	if v := CheckSharedSetOnRoot(sharedRoot()); len(v) != 0 {
		t.Errorf("the shared root fails its own check:\n%s", strings.Join(v, "\n"))
	}

	hand := &cobra.Command{Use: "hand"}
	for _, name := range CommonSetFlagNames {
		hand.PersistentFlags().String(name, "", "my own "+name)
	}
	if v := CheckSharedSetOnRoot(hand); len(v) != 4 {
		t.Errorf("a hand-rolled set passed; expected 4 violations, got %d:\n%s", len(v), strings.Join(v, "\n"))
	}
	if v := CheckSharedSetOnRoot(&cobra.Command{Use: "none"}); len(v) != 4 {
		t.Errorf("a root with no set passed; expected 4 violations, got %d", len(v))
	}
}

// TestCheckGroupsTakeNoAction_IsRedOnABareActingGroup shows the group checker can fail: a group that acts when
// invoked bare is reported by its path, a leaf that acts is not, and the shared root passes its own check.
func TestCheckGroupsTakeNoAction_IsRedOnABareActingGroup(t *testing.T) {

	if v := CheckGroupsTakeNoAction(sharedRoot()); len(v) != 0 {
		t.Errorf("the shared root fails its own check:\n%s", strings.Join(v, "\n"))
	}

	root := &cobra.Command{Use: "probe"}
	group := &cobra.Command{Use: "repo", RunE: func(*cobra.Command, []string) error { return nil }}
	group.AddCommand(&cobra.Command{Use: "list", RunE: func(*cobra.Command, []string) error { return nil }})
	root.AddCommand(group)
	root.AddCommand(&cobra.Command{Use: "leaf", Run: func(*cobra.Command, []string) {}})

	v := CheckGroupsTakeNoAction(root)
	if len(v) != 1 || !strings.Contains(v[0], "probe repo") {
		t.Errorf("expected the one bare-acting group, probe repo; got %d:\n%s", len(v), strings.Join(v, "\n"))
	}
}

// sharedRoot builds a root the way every program does: the shared constructor, which carries the common
// set by construction.
//
// It takes no name. Every caller wanted the same one, and a parameter with a single value is a parameter a
// reader has to check before trusting what a test asserts.
func sharedRoot() *cobra.Command {
	return NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
}

// TestRunInteractive_RefusesWithoutATerminal pins the seam's refusal: no terminal, no launch, and the
// message names the alternative.
func TestRunInteractive_RefusesWithoutATerminal(t *testing.T) {

	previous := isTerminal
	isTerminal = func(*os.File) bool { return false }
	t.Cleanup(func() { isTerminal = previous })

	err := RunInteractive(exec.CommandContext(context.Background(), "vi"),
		"run `probe config path` and open the file yourself")
	if err == nil {
		t.Fatal("RunInteractive launched an editor with no terminal")
	}
	if !strings.Contains(err.Error(), "config path") {
		t.Errorf("the refusal does not name the alternative: %v", err)
	}
}

// TestRunInteractive_HandsOverWithATerminal pins the handoff: with a terminal, the child runs with the
// process's streams. A no-op child stands in for the editor.
func TestRunInteractive_HandsOverWithATerminal(t *testing.T) {

	previous := isTerminal
	isTerminal = func(*os.File) bool { return true }
	t.Cleanup(func() { isTerminal = previous })

	child := exec.CommandContext(context.Background(), "true")
	if runtime.GOOS == "windows" {
		child = exec.CommandContext(context.Background(), "cmd", "/c", "exit", "0")
	}
	if err := RunInteractive(child, "irrelevant"); err != nil {
		t.Fatalf("the handoff failed: %v", err)
	}
	if child.Stdout != os.Stdout || child.Stdin != os.Stdin {
		t.Error("the child did not receive the process's terminal")
	}
}

// numberedLines returns the lines that a fixture numbers in a comment, in the order of the walk.
//
// Parameters:
//   - `t`: the test harness.
//   - `directory`: the fixture's directory, read with every directory below it.
//
// Returns:
//   - `[]string`: each line, as `file:line`.
func numberedLines(t *testing.T, directory string) []string {

	t.Helper()

	var lines []string
	numbered := regexp.MustCompile(`// \d+(:|$)`)
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// A Windows checkout may have rewritten the fixture's line endings.
		text := strings.ReplaceAll(string(source), "\r\n", "\n")
		for i, line := range strings.Split(text, "\n") {
			if numbered.MatchString(line) {
				lines = append(lines, fmt.Sprintf("%s:%d", path, i+1))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return lines
}

// reportedLines returns the line of each violation, in the order of the walk.
//
// Parameters:
//   - `violations`: the report, each entry `file:line:column: what`.
//
// Returns:
//   - `[]string`: each line, as `file:line`.
func reportedLines(violations []string) []string {

	lines := make([]string, 0, len(violations))
	for _, violation := range violations {
		file, rest, _ := strings.Cut(violation, ".go:")
		line, _, _ := strings.Cut(rest, ":")
		lines = append(lines, file+".go:"+line)
	}

	return lines
}

// hasPrefix reports whether any line starts with the prefix.
func hasPrefix(lines []string, prefix string) bool {
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}
