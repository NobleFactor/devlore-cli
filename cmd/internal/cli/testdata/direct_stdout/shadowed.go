// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package bad

import (
	"bytes"
	text "fmt"
	system "os"
	"os/exec"
)

var separator = text.Sprint(system.PathSeparator)

type printer struct{}

func (printer) Println(...any) {}

func (printer) print(...any) {}

// shadowed gives its parameters and a variable the names of two packages and of a builtin.
func shadowed(system *exec.Cmd, text printer, captured *bytes.Buffer) {
	system.Stdout = captured // a field of the child: not reported
	text.Println(separator)  // a method: not reported
	text.print(separator)    // a method: not reported
	println := text.Println
	println(separator) // a variable: not reported
}

func declaredLater() {
	system := system.Stdout // 1: the package, until the variable of that name is there
	_ = system.Sync()       // a method of the variable: not reported
}
