// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package fsroot_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/NobleFactor/devlore-cli/pkg/fsroot"
)

// openHome makes a home and opens it as a root, which the test closes.
//
// Parameters:
//   - `t`: the test.
//   - `home`: the path of the home.
//
// Returns:
//   - `fsroot.Dir`: the root.
func openHome(t *testing.T, home string) fsroot.Dir {

	t.Helper()

	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := fsroot.OpenExisting(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}

// TestSymlink_LeadsToADirectory proves that the system follows a link to a directory, wherever the directory lies.
//
// Windows has one kind of link for files and one for directories, and can't follow the first to a directory. The layer
// lies outside the root, as one outside the home does in a deploy. It holds a link of its own, as the base layer does
// for the skills of each agent's host. The user's link leads to a directory that sits deeper than the link.
func TestSymlink_LeadsToADirectory(t *testing.T) {

	base := t.TempDir()
	home, layer := filepath.Join(base, "home"), filepath.Join(base, "layer")
	root := openHome(t, home)
	for _, directory := range []string{
		filepath.Join(home, "tool"), filepath.Join(home, "kept", "deep"), filepath.Join(layer, "tool"),
	} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "held"), []byte("held"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for link, endpoint := range map[string]string{
		filepath.Join(home, "linked"): filepath.Join("kept", "deep"),
		filepath.Join(layer, "own"):   filepath.Join(layer, "tool"),
	} {
		if err := os.Symlink(endpoint, link); err != nil {
			t.Fatal(err)
		}
	}

	for path, target := range map[string]string{
		"inside":      "tool",
		"outside":     filepath.Join("..", "layer", "tool"),
		"absolute":    filepath.Join(layer, "tool"),
		"a-link":      filepath.Join("..", "layer", "own"),
		"linked/tool": filepath.Join("..", "..", "..", "layer", "tool"),
	} {
		link := root.NewPath(path)
		if err := root.Symlink(target, link); err != nil {
			t.Errorf("the link %s: %v", path, err)
			continue
		}
		if content, err := os.ReadFile(filepath.Join(link.Abs(), "held")); err != nil || string(content) != "held" {
			t.Errorf("the file in %s holds %q (err %v), want %q", path, content, err, "held")
		}
		if endpoint, err := os.Readlink(link.Abs()); err != nil || endpoint != target {
			t.Errorf("%s links to %q (err %v), want %q", path, endpoint, err, target)
		}
		if err := root.Symlink(target, link); !errors.Is(err, fs.ErrExist) {
			t.Errorf("a second link at %s: %v, want %v", path, err, fs.ErrExist)
		}
	}
}

// TestSymlink_StaysInTheRoot proves that no link goes in a directory outside the root, though a link in the root leads
// there, and that none goes in a missing directory.
func TestSymlink_StaysInTheRoot(t *testing.T) {

	base := t.TempDir()
	home, elsewhere := filepath.Join(base, "home"), filepath.Join(base, "elsewhere")
	root := openHome(t, home)
	if err := os.Mkdir(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, endpoint := range map[string]string{
		"absolute": elsewhere, "relative": filepath.Join("..", "elsewhere"),
	} {
		if err := os.Symlink(endpoint, filepath.Join(home, name)); err != nil {
			t.Fatal(err)
		}
	}

	for _, path := range []string{"absolute/link", "relative/link", "missing/link"} {
		if err := root.Symlink(home, root.NewPath(path)); err == nil {
			t.Errorf("the root made the link %s, want an error", path)
		}
	}
	if entries, err := os.ReadDir(elsewhere); err != nil || len(entries) != 0 {
		t.Errorf("the directory outside the root holds %v (err %v), want nothing", entries, err)
	}
}
