//go:build ignore

// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Command generate is a fixture: a program in the folder of another package.
package main

import "fmt"

func main() {
	fmt.Println("a result") // 1: a second package in the folder
}
