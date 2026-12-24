// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package file

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/NobleFactor/devlore-cli/pkg/op"
)

// The tests in this file prove what the provider does below a link to a directory, which a user makes to keep the
// directory elsewhere, and the system makes for /etc on macOS.

// TestLink_ThroughALinkedDirectory proves that a link placed through a linked directory leads to its source, however
// deep the two directories sit, and that a second call finds it correct (#1265).
func TestLink_ThroughALinkedDirectory(t *testing.T) {

	for _, linked := range []string{"beside", "one/down", "two/levels/down"} {
		t.Run(linked, func(t *testing.T) {

			tmp := t.TempDir()
			writeTestFile(t, tmp, "source", "data")
			home := filepath.Join(tmp, "home")
			if err := os.MkdirAll(filepath.Join(home, filepath.FromSlash(linked)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.FromSlash(linked), filepath.Join(home, ".app")); err != nil {
				t.Fatal(err)
			}

			p := testProvider(t, tmp)
			linkPath := filepath.Join(home, ".app", "config")
			for _, call := range []string{"first", "second"} {
				_, receipt, err := p.Link(
					testActivation(t, p.RuntimeEnvironment()), filepath.Join(tmp, "source"), linkPath, false)
				if err != nil {
					t.Fatalf("%s Link() error = %v", call, err)
				}
				if made := receipt != nil; made != (call == "first") {
					t.Errorf("%s Link() made a link: %t", call, made)
				}
				if content, err := os.ReadFile(linkPath); err != nil || string(content) != "data" {
					t.Errorf("after the %s Link(), the link leads to %q (err %v), want the source", call, content, err)
				}
			}
		})
	}
}

// TestRemove_PruneKeepsALinkToADirectory proves that pruning removes the directories a removal empties, and stops at a
// link to a directory (#1264).
func TestRemove_PruneKeepsALinkToADirectory(t *testing.T) {

	tmp := t.TempDir()
	kept := filepath.Join(tmp, "kept")
	if err := os.MkdirAll(filepath.Join(kept, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(kept, "sub"), "config", "data")
	link := filepath.Join(tmp, ".app")
	if err := os.Symlink("kept", link); err != nil {
		t.Fatal(err)
	}

	p := testProvider(t, tmp)
	target := mustDiscoverRegular(t, p, filepath.Join(link, "sub", "config"))
	if _, _, err := p.Remove(
		testActivation(t, p.RuntimeEnvironment()), target, true, "", op.MissingResourcePolicyStop); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}

	if _, err := os.Lstat(filepath.Join(kept, "sub")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the emptied directory stands (err %v), want it removed", err)
	}
	if endpoint, err := os.Readlink(link); err != nil || endpoint != "kept" {
		t.Errorf("the link leads to %q (err %v), want it left as it was", endpoint, err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("the directory the link leads to: %v, want it left", err)
	}
}
