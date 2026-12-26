// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/NobleFactor/devlore-cli/cmd/devlore-test/devloretest"
	"github.com/NobleFactor/devlore-cli/cmd/lore/lore"
	"github.com/NobleFactor/devlore-cli/cmd/star/star"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ"
)

// TestRun_EveryProgramHasATree is #787's guard: the reference covers the four programs of the suite, by name,
// so a fifth program -- or a dropped one -- fails here rather than on the published site. star's tree must
// carry a bundled extension's command, since the extensions are most of what star is.
func TestRun_EveryProgramHasATree(t *testing.T) {

	out := t.TempDir()
	if err := run(out, "test"); err != nil {
		t.Fatalf("run: %v", err)
	}

	// A program's root page is `<program>.md`; its commands are pages under `<program>/`.
	for _, program := range programs {
		if _, err := os.Stat(filepath.Join(out, program+".md")); err != nil {
			t.Errorf("%s: no root page: %v", program, err)
		}
		if entries, err := os.ReadDir(filepath.Join(out, program)); err != nil || len(entries) == 0 {
			t.Errorf("%s: no command pages under %s: %v", program, filepath.Join(out, program), err)
		}
	}

	// A bundled extension's page -- `lint go` is compiled into the binary -- and not a deployed one: star's root
	// also loads whatever extensions the machine has under its share directory, so a page such as `gh/issues/report`
	// exists where noblefactor-ops is deployed and nowhere in CI.
	if _, err := os.Stat(filepath.Join(out, "star", "lint", "go.md")); err != nil {
		t.Errorf("star's tree has no page for a bundled extension command: %v", err)
	}
}

// TestHelp_FitsANarrowTerminal asks every command of every program for its help in a terminal of 32 columns. No line
// may be wider, unless it is one word, the name of a flag, or for the reader to copy: a usage, or what a description has
// below `Examples:`. Each of those examples is there as its author wrote it, and a command is nowhere else.
//
// The tests in cmd/internal/cli hold the layout. This one holds the programs to it, with the names and the descriptions
// that they have: a program with a template of its own, or a list that no wrapper sees, fails here.
func TestHelp_FitsANarrowTerminal(t *testing.T) {

	const width = 32
	t.Setenv("COLUMNS", strconv.Itoa(width))

	starRoot, starApplication := star.NewRootCmd()
	t.Cleanup(func() {
		if err := starApplication.Close(); err != nil {
			t.Error(err)
		}
	})

	copied := 0
	var check func(cmd *cobra.Command)
	check = func(cmd *cobra.Command) {
		var help bytes.Buffer
		cmd.SetOut(&help)
		if err := cmd.Help(); err != nil {
			t.Fatalf("%s: %v", cmd.CommandPath(), err)
		}
		lines := strings.Split(help.String(), "\n")

		examples := map[string]bool{}
		below := false
		for _, line := range strings.Split(cmd.Long, "\n") {
			line = strings.TrimRight(line, " ")
			switch {
			case line == "":
			case line[0] != ' ':
				below = line == "Examples:" || line == "Example:"
			case below:
				examples[line] = true
				if !slices.Contains(lines, line) {
					t.Errorf("%s: its help changes an example: %q", cmd.CommandPath(), line)
				}
			case strings.HasPrefix(strings.TrimSpace(line), cmd.Root().Name()+" "):
				t.Errorf("%s: a command to copy goes below a line that says `Examples:`: %q", cmd.CommandPath(), line)
			}
		}
		copied += len(examples)

		usage := false
		for _, line := range lines {
			switch line {
			case "Usage:":
				usage = true
			case "Available Commands:", "Flags:", "Global Flags:":
				usage = false
			}
			text := strings.TrimSpace(line)
			whole := usage || examples[line] || strings.HasPrefix(text, "-")
			if len([]rune(line)) > width && strings.Contains(text, " ") && !whole {
				t.Errorf("%s: a line of its help has %d columns: %q", cmd.CommandPath(), len([]rune(line)), line)
			}
		}
		for _, sub := range cmd.Commands() {
			check(sub)
		}
	}
	for _, root := range []*cobra.Command{
		writ.NewRootCmd(), lore.NewRootCmd(), starRoot, devloretest.NewRootCmd(),
	} {
		copied = 0
		check(root)
		if copied == 0 {
			t.Errorf("%s: no description has an example, and `self install` has three", root.Name())
		}
	}

	// One command by name, so that the test can't pass because it finds none in its place.
	var help bytes.Buffer
	starRoot.SetOut(&help)
	if err := starRoot.Help(); err != nil {
		t.Fatal(err)
	}
	const example = "\n  star completion bash > /etc/bash_completion.d/star\n"
	if !strings.Contains(help.String(), example) {
		t.Errorf("at %d columns the help of star has no %q:\n%s", width, example, help.String())
	}
}
