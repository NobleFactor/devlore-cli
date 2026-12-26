// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"os"
	"path/filepath"
	"regexp"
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

// TestCommandNamed pins that a name has one word for each level, so that every page `man --install` writes can be
// displayed too, and that a name with a word too many belongs to no command.
func TestCommandNamed(t *testing.T) {

	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})

	for name, want := range map[string]string{"": "probe", "version": "probe version", "config get": "probe config get"} {
		found, err := commandNamed(root, strings.Fields(name))
		if err != nil {
			t.Errorf("%q: %v", name, err)
		} else if found.CommandPath() != want {
			t.Errorf("%q names %s, want %s", name, found.CommandPath(), want)
		}
	}

	for _, name := range []string{"nosuch", "config nosuch", "config get nosuch"} {
		found, err := commandNamed(root, strings.Fields(name))
		if err == nil {
			t.Errorf("%q names %s, want no command", name, found.CommandPath())
		} else if want := "unknown command: " + name; err.Error() != want {
			t.Errorf("%q gives %q, want %q", name, err, want)
		}
	}
}

// TestNewManCmd_ExamplesNameCommands pins that the help of `man` shows only pages that every program has.
func TestNewManCmd_ExamplesNameCommands(t *testing.T) {

	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
	man, err := commandNamed(root, []string{"man"})
	if err != nil {
		t.Fatal(err)
	}

	examples := regexp.MustCompile(`(?m)^ {2}probe man ([a-z ]*[a-z])`).FindAllStringSubmatch(man.Long, -1)
	if len(examples) == 0 {
		t.Error("the help of man has no example that names a command")
	}
	for _, example := range examples {
		if _, err := commandNamed(root, strings.Fields(example[1])); err != nil {
			t.Errorf("%q: %v", example[0], err)
		}
	}
}

// TestNewManCmd_TakesManyWordsOrOneDirectory pins that only a command's name has many words. A second directory is
// refused, and nothing is installed.
func TestNewManCmd_TakesManyWordsOrOneDirectory(t *testing.T) {

	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
	root.SetArgs([]string{"--silent", "man", "config", "get", "nosuch"})
	if err := root.Execute(); err == nil || err.Error() != "unknown command: config get nosuch" {
		t.Errorf("a name of three words gives %v, want a refusal that names all three", err)
	}

	directory := filepath.Join(t.TempDir(), "man1")
	root = NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
	root.SetArgs([]string{"--silent", "man", "--install", directory, directory})
	if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "accepts at most 1 arg(s)") {
		t.Errorf("two directories give %v, want a refusal", err)
	}
	if _, err := os.Stat(directory); !os.IsNotExist(err) {
		t.Errorf("the refusal left %s behind: %v", directory, err)
	}
}
