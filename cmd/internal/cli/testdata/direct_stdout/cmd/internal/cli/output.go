// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Package cli is a fixture: the shared package, with the two functions that may reach stdout, and one that may not.
package cli

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

// Emit is one of the two: not reported.
func Emit(command *cobra.Command, value any) {
	fmt.Fprintln(command.OutOrStdout(), value)
}

// RunInteractive is the other: not reported.
func RunInteractive(child *exec.Cmd) error {
	child.Stdout = os.Stdout
	return child.Run()
}

func printed(value any) {
	fmt.Println(value) // 1: any other function of the package
}
