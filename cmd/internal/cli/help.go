// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"errors"
	"os"
	"strings"
	"time"

	"github.com/NobleFactor/devlore-cli/cmd/internal/devlore"
	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"
)

// NewHelpCmd creates the help command, which displays the installed man page of a command, or prints its `--help`.
//
// It prints that too where the system has no `man`, and where there is no terminal for the pager: a script that pipes
// the help gets the text.
//
// Parameters:
//   - `rootCmd`: the program's root command.
//   - `header`: the man page header metadata.
//
// Returns:
//   - `*cobra.Command`: the command.
func NewHelpCmd(rootCmd *cobra.Command, header ManHeader) *cobra.Command {

	return &cobra.Command{
		Use:   "help [<command>...]",
		Short: "Help about any command",
		Long: `Display help for ` + rootCmd.Name() + ` commands.

In a terminal, this displays the man page of the command if that is installed
in $XDG_DATA_HOME/man/man1, where man --install puts it. Otherwise it prints
what the command prints for --help.

Examples:
  ` + rootCmd.Name() + ` help               # help for ` + rootCmd.Name() + ` itself
  ` + rootCmd.Name() + ` help config get    # help for config get
`,
		// `--help` reads no configuration and ignores a wrong `--output`, and so does this: a reader may need it to
		// repair a broken file.
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
		RunE: func(_ *cobra.Command, args []string) error {
			targetCmd, err := commandNamed(rootCmd, args)
			if err != nil {
				return err
			}

			// Cobra gives a command its `--help` when it runs, and this one doesn't.
			targetCmd.InitDefaultHelpFlag()

			manPath := manPagePath(rootCmd.Name(), targetCmd, rootCmd)

			if page, err := os.Stat(manPath); err == nil && page.Mode().IsRegular() && hasTerminal() {
				h := &doc.GenManHeader{
					Title:   header.Title,
					Section: header.Section,
					Date:    new(time.Now()),
					Source:  header.Source,
					Manual:  header.Manual,
				}
				if err := DisplayManPage(targetCmd, h); !errors.Is(err, ErrManNotAvailable) {
					return err
				}
			}

			return targetCmd.Help()
		},
	}
}

// manPagePath returns the expected path for a command's man page.
// For root command: <tool>.1
// For subcommand: <tool>-<subcommand>.1
func manPagePath(toolName string, targetCmd, rootCmd *cobra.Command) string {
	if targetCmd == rootCmd {
		return devlore.ManPath(toolName + ".1")
	}

	// Build the command path (e.g., "lore-deploy" for "lore deploy")
	var parts []string
	for cmd := targetCmd; cmd != nil && cmd != rootCmd; cmd = cmd.Parent() {
		parts = append([]string{cmd.Name()}, parts...)
	}
	manName := toolName + "-" + strings.Join(parts, "-") + ".1"
	return devlore.ManPath(manName)
}
