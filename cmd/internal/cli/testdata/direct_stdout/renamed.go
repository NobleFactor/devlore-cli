// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package bad

import (
	text "fmt"
	"io"
	system "os"
)

// sink is a type for another file to convert to.
type sink io.Writer

// renamed reaches stdout through packages that this file gives names of its own.
func renamed(out io.Writer) {
	text.Println("a result")                         // 1: fmt under another name
	_, _ = io.WriteString(system.Stdout, "a result") // 2: os under another name

	_ = system.Stdout.Fd()   // a read: not reported
	_ = out == system.Stdout // a comparison: not reported
}
