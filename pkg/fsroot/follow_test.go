// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package fsroot_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/NobleFactor/devlore-cli/pkg/fsroot"
)

// TestFollow proves that a directory comes back as the root spells it, with the links below the root followed, and that
// a directory outside the root is refused (#1265).
//
// The root's own path goes through a link, as one below /tmp does on macOS. The root is laid out like a Mac's, whose
// /etc is a link to private/etc.
func TestFollow(t *testing.T) {

	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "private", "etc", "paths.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "root")
	for link, endpoint := range map[string]string{
		root:                            directory,
		filepath.Join(directory, "etc"): filepath.Join("private", "etc"),
		filepath.Join(directory, "out"): t.TempDir(),
	} {
		if err := os.Symlink(endpoint, link); err != nil {
			t.Fatal(err)
		}
	}

	for path, want := range map[string]string{
		".":               ".",
		"private/etc":     "private/etc",
		"etc":             "private/etc",
		"etc/paths.d":     "private/etc/paths.d",
		"private/../etc/": "private/etc",
	} {
		got, err := fsroot.Follow(root, filepath.Join(root, filepath.FromSlash(path)))
		if err != nil || got != filepath.Join(root, filepath.FromSlash(want)) {
			t.Errorf("Follow(%s) = %q, %v; want %s below the root", path, got, err, want)
		}
	}
	for _, path := range []string{"out", "..", "missing"} {
		if got, err := fsroot.Follow(root, filepath.Join(root, path)); err == nil {
			t.Errorf("Follow(%s) = %q, want an error", path, got)
		}
	}
}
