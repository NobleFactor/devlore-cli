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
	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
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
// may be wider, unless it is one word, the name of a flag, or a command line for the reader to copy. Every command line
// that a description has is there whole.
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

	commands := 0
	var check func(cmd *cobra.Command)
	check = func(cmd *cobra.Command) {
		var help bytes.Buffer
		cmd.SetOut(&help)
		if err := cmd.Help(); err != nil {
			t.Fatalf("%s: %v", cmd.CommandPath(), err)
		}
		lines := strings.Split(help.String(), "\n")

		command := cli.CommandPattern(cmd.Root().Name())
		for _, line := range strings.Split(cmd.Long, "\n") {
			line = strings.TrimRight(line, " ")
			if !command.MatchString(line) {
				continue
			}
			commands++
			if !slices.Contains(lines, line) {
				t.Errorf("%s: its help breaks a command that a reader copies: %q", cmd.CommandPath(), line)
			}
		}

		copied := false
		for _, line := range lines {
			switch line {
			case "Usage:", "Aliases:", "Examples:":
				copied = true
			case "Available Commands:", "Flags:", "Global Flags:":
				copied = false
			}
			text := strings.TrimSpace(line)
			whole := copied || strings.HasPrefix(text, "-") || command.MatchString(line)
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
		commands = 0
		check(root)
		if commands == 0 {
			t.Errorf("%s: no description has a command to copy, and `self install` has three", root.Name())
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
