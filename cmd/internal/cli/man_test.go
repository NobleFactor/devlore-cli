// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNewManCmd_IsListed pins `man` beside the other commands that the shared root carries. It is the one route to the
// pages (10-command-line-interface.md §12), and nobody finds a route that the help leaves out.
func TestNewManCmd_IsListed(t *testing.T) {

	man, _, err := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"}).Find([]string{"man"})
	if err != nil {
		t.Fatal(err)
	}
	if !man.IsAvailableCommand() {
		t.Error("the help of a program does not list man")
	}
}

// TestNewManCmd_InstallsIntoTheOperand pins the destination as an operand: a destination is never a flag (§4). The
// directory need not exist, and a relative one is refused rather than resolved against the working directory.
func TestNewManCmd_InstallsIntoTheOperand(t *testing.T) {

	directory := filepath.Join(t.TempDir(), "man1")

	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
	root.SetArgs([]string{"--silent", "man", "--install", directory})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(directory, "probe.1")); err != nil {
		t.Errorf("man --install did not write the program's page to the directory named: %v", err)
	}

	t.Chdir(t.TempDir())
	root = NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
	root.SetArgs([]string{"--silent", "man", "--install", "man1"})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "not an absolute path") {
		t.Errorf("a relative directory gives %v, want a refusal that says why", err)
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Errorf("the refusal left something in the working directory: %v (err %v)", entries, err)
	}
}
