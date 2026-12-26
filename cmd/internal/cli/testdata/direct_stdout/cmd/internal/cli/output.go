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

type printer struct{}

// Emit is a method, which only shares its name with the function.
func (printer) Emit(value any) {
	fmt.Println(value) // 2: the sink's name on a method
}

// RunInteractive is too.
func (printer) RunInteractive(child *exec.Cmd) {
	child.Stdout = os.Stdout // 3: the handoff's name on a method
}
