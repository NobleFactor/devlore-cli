// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

//go:build unix

package deploy

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCanArchive proves what an archive needs: a recovery site the account can write, on the file's own filesystem.
func TestCanArchive(t *testing.T) {

	writable, closed, used := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(used, ".devlore", "recovery"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{closed, used} {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(dir, 0o755); err != nil {
				t.Errorf("make %s writable: %v", dir, err)
			}
		})
	}

	cases := []struct {
		name, runRoot, target string
		want                  bool
	}{
		{name: "a root the account can write", runRoot: writable, target: filepath.Join(writable, ".zshrc"), want: true},
		{name: "a site it can write under a root it can't", runRoot: used, target: filepath.Join(used, ".zshrc"), want: true},
		{name: "a root it can't write", runRoot: closed, target: filepath.Join(closed, ".zshrc")},
		{name: "a file on another filesystem", runRoot: writable, target: os.DevNull},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			if c.runRoot == closed && os.Geteuid() == 0 {
				t.Skip("root can write to a directory whose mode forbids it")
			}
			if got := canArchive(c.runRoot, c.target); got != c.want {
				t.Errorf("canArchive(%s, %s) = %t, want %t", c.runRoot, c.target, got, c.want)
			}
		})
	}
}
