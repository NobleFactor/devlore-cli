// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

//go:build windows

package fsroot

import (
	"os"
	"path/filepath"
)

// makeSymlink creates a symbolic link of the kind that its target needs.
//
// Windows has one kind of link for files and one for directories, and can't follow a link for files to a directory.
// [os.Root.Symlink] makes a link for directories only when the root can reach the directory. So it picks the wrong kind
// for a directory outside the root, such as one in a layer that lies outside the home. [os.Symlink] looks at the
// directory itself, wherever it lies.
//
// Residual, stated rather than hidden: [os.Symlink] works by path, not by handle. [follow] finds the directory that the
// link goes in, and refuses one outside the root. Only someone who can replace that directory between the two calls
// could redirect the link.
//
// Parameters:
//   - `root`: the root that the link goes in.
//   - `target`: the link destination.
//   - `link`: the path at which to create the link.
//
// Returns:
//   - `error`: any error from [os.Root.Symlink], or from [os.Symlink] for a directory.
func makeSymlink(root *os.Root, target string, link Path) error {

	directory, err := follow(root.Name(), filepath.Dir(link.abs))
	if err != nil {
		return root.Symlink(target, link.rel) // The root refuses the path too, and says why in its own words.
	}

	destination := target
	if !filepath.IsAbs(target) {
		destination = filepath.Join(directory, target)
	}
	if info, err := os.Stat(destination); err != nil || !info.IsDir() {
		return root.Symlink(target, link.rel)
	}

	// Unsandboxed: the root makes a link for files when it can't reach the directory.
	return os.Symlink(target, filepath.Join(directory, filepath.Base(link.abs)))
}
