// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

//go:build !windows

package fsroot

import "os"

// makeSymlink creates a symbolic link through the root. Unix has one kind of link, so there's nothing to choose.
//
// Windows has two kinds, and its build makes the choice: see symlink_windows.go.
//
// Parameters:
//   - `root`: the root that the link goes in.
//   - `target`: the link destination.
//   - `link`: the path at which to create the link.
//
// Returns:
//   - `error`: any error from [os.Root.Symlink].
func makeSymlink(root *os.Root, target string, link Path) error {
	return root.Symlink(target, link.rel)
}
