// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Package bad is a fixture: ways a command package can reach stdout without the sink, each numbered in a comment, and
// the questions to os.Stdout and the comparisons with it, which write nothing. NoDirectStdout must report the numbered
// lines and no other, here and in the files beside this one.
package bad

import (
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

func writes() {
	fmt.Println("a result")                  // 1
	fmt.Printf("%d\n", 1)                    // 2
	fmt.Fprintln(os.Stdout, "a result")      // 3
	_, _ = os.Stdout.WriteString("a result") // 4
	println("a result")                      // 5

	child := exec.Command("vi")
	child.Stdout = os.Stdout // 6: the handoff, outside RunInteractive
	_ = child

	command := &cobra.Command{}
	fmt.Fprintln(command.OutOrStdout(), "a result") // 7: stdout under another name (#794)

	_, _ = io.WriteString(os.Stdout, "a result") // 8: any function that takes a writer
	var out io.Writer = os.Stdout                // 9: a name that writes later
	_ = []io.Writer{out, os.Stdout}              // 10: one of several

	_ = os.Stdout.Fd()      // a read: not reported
	_ = os.Stdout.Name()    // a read: not reported
	_, _ = os.Stdout.Stat() // a read: not reported
	_ = out == os.Stdout    // a comparison: not reported
	_ = os.Stdout != nil    // a comparison: not reported
	switch out {
	case os.Stdout: // a comparison: not reported
	}
	_ = io.MultiWriter(os.Stdout) == nil // 11: a comparison whose operand hands the stream on
	_ = io.Writer(os.Stdout) == out      // a comparison that converts the stream: not reported
	switch out {
	case (io.Writer)(os.Stdout), sink(os.Stdout), interface{ io.Writer }(os.Stdout): // conversions: not reported
	}

	show := fmt.Println // 12: a function that writes later
	show("a result")
	destination := command.OutOrStdout // 13: the same, for the command's stdout
	fmt.Fprintln(destination(), "a result")

	fmt.Fprintln(os.Stderr, "narration") // stderr: not reported
}
