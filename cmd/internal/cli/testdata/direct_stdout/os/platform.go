// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Package platform is a fixture: its path ends in the name of a standard package, and its own name is another.
package platform

import "io"

// Name is something to print.
const Name = "probe"

// Stream is something to convert to.
type Stream io.Writer

// Open is something to call.
func Open(w io.Writer) io.Writer {
	return w
}
