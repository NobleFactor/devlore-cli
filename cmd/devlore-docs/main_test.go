// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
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

// TestHelp_FitsTheTerminal asks every command of every program for its help, as a reader does, in terminals of 16 to 120
// columns. The commands that Cobra and the shared root add when a program runs, `help` and `completion`, are among them.
//
//   - What a reader copies is there exactly as its author wrote it, and in its order: each block below `Examples:`, and
//     each line that starts with a tab.
//   - Each usage, each line of aliases and each name of a flag stands whole on a line.
//   - No other line is wider than the terminal, unless it's one word or a heading of Cobra's.
//   - A line of a description that names one of the program's commands stands below `Examples:`.
//
// The tests in cmd/internal/cli hold the layout. This one holds the programs to it, with the names and the descriptions
// that they have: a program with a template of its own, or a list that no wrapper sees, fails here.
func TestHelp_FitsTheTerminal(t *testing.T) {

	starRoot, starApplication := star.NewRootCmd()
	t.Cleanup(func() {
		if err := starApplication.Close(); err != nil {
			t.Error(err)
		}
	})

	for _, root := range []*cobra.Command{writ.NewRootCmd(), lore.NewRootCmd(), starRoot, devloretest.NewRootCmd()} {
		t.Run(root.Name(), func(t *testing.T) {

			// One run adds the commands that a program has only when it runs.
			helpOf(t, root, 80)
			for _, path := range [][]string{{"help"}, {"completion", "bash"}, {"config", "get"}} {
				if _, rest, err := root.Find(path); err != nil || len(rest) > 0 {
					t.Errorf("the walk misses %s %s: %v", root.Name(), strings.Join(path, " "), err)
				}
			}

			namesACommand := commandFinder(root)
			copied := 0
			var check func(cmd *cobra.Command)
			check = func(cmd *cobra.Command) {
				blocks, rest := examplesOf(cmd)
				copied += len(blocks)
				for _, line := range rest {
					if namesACommand(line) {
						t.Errorf("%s: a command to copy goes below a line that says `Examples:`: %q", cmd.CommandPath(), line)
					}
				}
				for _, width := range []int{16, 24, 32, 60, 80, 120} {
					checkHelp(t, cmd, blocks, rest, helpOf(t, cmd, width), width)
				}
				for _, sub := range cmd.Commands() {
					check(sub)
				}
			}
			check(root)

			// `self install` has three examples, and Cobra's `completion` has more.
			if copied < 4 {
				t.Errorf("%d blocks to copy, so the walk looks at too little", copied)
			}
		})
	}

	// One example by name, so that the test can't pass because it finds none.
	const example = "star completion bash > /etc/bash_completion.d/star"
	if blocks, _ := examplesOf(starRoot); !strings.Contains(strings.Join(blocks, "\n"), example) {
		t.Errorf("the examples of star don't have %q: %q", example, blocks)
	}
}

// TestNamesACommand_WhateverComesFirst pins what counts as a command in the test above: a line that names the program and
// then one of its commands or a flag, whatever comes before it. After an arrow, a row of a table says what to run, and that
// wraps with the row.
func TestNamesACommand_WhateverComesFirst(t *testing.T) {

	namesACommand := commandFinder(lore.NewRootCmd())
	for line, want := range map[string]bool{
		"  lore deploy docker":                                true,
		"  lore --dry-run":                                    true,
		"  DEVLORE_VERSION=v0.1.0 lore self upgrade":          true,
		"  sudo lore deploy docker":                           true,
		"  eval \"$(lore config get lore.shell)\"":            true,
		"  lore          installs packages, and deploys them": false,
		"  lore.repos    the repositories that lore reads":    false,
		"  the lore that a package brings":                    false,
		"  absent        the package is gone → lore deploy":   false,
	} {
		if got := namesACommand(line); got != want {
			t.Errorf("%q: %t, want %t", line, got, want)
		}
	}
}

// region HELPER FUNCTIONS

// helpOf runs a program for the help of one of its commands, and returns what it prints.
//
// Parameters:
//   - `t`: the test harness.
//   - `cmd`: the command.
//   - `width`: the columns of the terminal.
//
// Returns:
//   - `string`: the help.
func helpOf(t *testing.T, cmd *cobra.Command, width int) string {

	t.Helper()
	t.Setenv("COLUMNS", strconv.Itoa(width))

	var help bytes.Buffer
	root := cmd.Root()
	root.SetOut(&help)
	root.SetArgs(append(strings.Fields(cmd.CommandPath())[1:], "--help"))
	if err := root.Execute(); err != nil {
		t.Fatalf("%s --help: %v", cmd.CommandPath(), err)
	}

	return help.String()
}

// examplesOf splits a command's description into what a reader copies from it and the rest.
//
// Parameters:
//   - `cmd`: the command.
//
// Returns:
//   - `blocks`: the text of each block below `Examples:` or `Example:`, of each line that starts with a tab, and of the
//     examples that a command has apart from its description.
//   - `rest`: every other line that has an indent.
func examplesOf(cmd *cobra.Command) (blocks, rest []string) {

	if cmd.Example != "" {
		blocks = append(blocks, cmd.Example)
	}

	var block []string
	below := false
	for _, line := range append(strings.Split(cmd.Long, "\n"), "end") {
		indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		switch {
		case indented && below, line == "" && below:
			block = append(block, line)
			continue
		case strings.HasPrefix(line, "\t"):
			blocks = append(blocks, line)
			continue
		case indented:
			rest = append(rest, line)
			continue
		case line == "":
			continue
		}
		if text := strings.TrimRight(strings.Join(block, "\n"), "\n"); text != "" {
			blocks = append(blocks, text)
		}
		block = nil
		below = line == "Examples:" || line == "Example:"
	}

	return blocks, rest
}

// commandFinder returns a function that tells whether a line names a program and then one of its commands or a flag. It
// passes over what follows an arrow, where a row of a table names a remedy.
//
// Parameters:
//   - `root`: the program's root command.
//
// Returns:
//   - `func(line string) bool`: the function.
func commandFinder(root *cobra.Command) func(line string) bool {

	var names []string
	for _, cmd := range root.Commands() {
		for _, name := range append([]string{cmd.Name()}, cmd.Aliases...) {
			names = append(names, regexp.QuoteMeta(name))
		}
	}

	command := regexp.MustCompile(`(^|[^\w./-])` + regexp.QuoteMeta(root.Name()) + ` (-|(` + strings.Join(names, "|") + `)\b)`)

	return func(line string) bool {
		line, _, _ = strings.Cut(line, "→")
		return command.MatchString(line)
	}
}

// checkHelp checks the help of one command at one width.
//
// Parameters:
//   - `t`: the test harness.
//   - `cmd`: the command.
//   - `blocks`: the examples in its description.
//   - `rows`: every other line of the description that has an indent.
//   - `help`: the help.
//   - `width`: the columns that it was printed for.
func checkHelp(t *testing.T, cmd *cobra.Command, blocks, rows []string, help string, width int) {

	t.Helper()

	whole := map[string]bool{"Available Commands:": true}
	for _, block := range blocks {
		if !strings.Contains("\n"+help, "\n"+block+"\n") {
			t.Errorf("%s at %d columns changes an example:\n%s\nwant\n%s", cmd.CommandPath(), width, help, block)
		}
		for _, line := range strings.Split(block, "\n") {
			whole[line] = true
		}
	}

	first := map[string]bool{}
	for _, line := range strings.Split(help, "\n") {
		column, _, _ := strings.Cut(strings.TrimSpace(line), "  ")
		first[column] = true
	}
	for _, name := range namesIn(cmd, rows) {
		if !first[name] {
			t.Errorf("%s at %d columns breaks %q:\n%s", cmd.CommandPath(), width, name, help)
		}
		whole["  "+name], whole["      "+name] = true, true
	}

	for _, line := range strings.Split(help, "\n") {
		if got := lipgloss.Width(line); got > width && !whole[line] && len(strings.Fields(line)) > 1 {
			t.Errorf("%s at %d columns has a line of %d: %q", cmd.CommandPath(), width, got, line)
		}
	}
}

// namesIn returns what a reader copies from the help of a command besides its examples: its usage, its aliases and the names
// of its flags, as Cobra and pflag write them before anything wraps, and the flag that a row of the description starts with.
//
// Parameters:
//   - `cmd`: the command, after a run, which adds the flags that every command has.
//   - `rows`: the rows of the description.
//
// Returns:
//   - `[]string`: the names, without the space before them.
func namesIn(cmd *cobra.Command, rows []string) []string {

	var names []string
	if cmd.Runnable() {
		names = append(names, cmd.UseLine())
	}
	if cmd.HasAvailableSubCommands() {
		names = append(names, cmd.CommandPath()+" [command]")
	}
	if len(cmd.Aliases) > 0 {
		names = append(names, cmd.NameAndAliases())
	}
	flags := strings.Split(cmd.LocalFlags().FlagUsages()+cmd.InheritedFlags().FlagUsages(), "\n")
	for _, row := range slices.Concat(rows, flags) {
		name, _, described := strings.Cut(strings.TrimSpace(row), "  ")
		if described && strings.HasPrefix(name, "-") && !strings.HasPrefix(name, "- ") {
			names = append(names, name)
		}
	}

	return names
}

// endregion
