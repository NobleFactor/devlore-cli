//go:build !windows

// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package bad

import "os/exec"

// elsewhere has the name of a function for Windows. A compiler never sees both, and the walk always does.
func elsewhere(os *exec.Cmd) {
	os.Stdout = nil // a field of the child: not reported
}
