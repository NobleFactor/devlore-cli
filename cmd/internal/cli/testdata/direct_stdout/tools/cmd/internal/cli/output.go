// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Package cli is a fixture: a package with the shared one's name and functions, in a folder whose path only ends the same.
package cli

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

// Emit only shares its name with the one that may reach stdout.
func Emit(command *cobra.Command, value any) {
	fmt.Fprintln(command.OutOrStdout(), value) // 1: the sink's name in another package
}

// RunInteractive does too.
func RunInteractive(child *exec.Cmd) error {
	child.Stdout = os.Stdout // 2: the handoff's name in another package
	return child.Run()
}
