// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// --- NewManCmd ---

// TestNewManCmd_IsListed pins `man` beside the other commands that the shared root carries.
//
// It's how a user gets the pages (10-command-line-interface.md §12), and nobody finds a command that the help leaves
// out.
func TestNewManCmd_IsListed(t *testing.T) {

	man, _, err := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"}).Find([]string{"man"})
	if err != nil {
		t.Fatal(err)
	}
	if !man.IsAvailableCommand() {
		t.Error("the help of a program does not list man")
	}
}

// TestNewManCmd_InstallsIntoTheOperand pins the destination as an operand: a destination is never a flag (§4).
//
// The directory need not exist, and a relative one is refused rather than resolved against the working directory. It
// gets the page of every command but `help` and `completion`, and nothing else.
func TestNewManCmd_InstallsIntoTheOperand(t *testing.T) {

	directory := filepath.Join(t.TempDir(), "man1")

	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
	root.SetArgs([]string{"--silent", "man", "--install", directory})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var want []string
	var list func(cmd *cobra.Command)
	list = func(cmd *cobra.Command) {
		if cmd.Name() == "help" || cmd.Name() == "completion" {
			return
		}
		want = append(want, strings.ReplaceAll(cmd.CommandPath(), " ", "-")+".1")
		for _, sub := range cmd.Commands() {
			list(sub)
		}
	}
	list(root)
	slices.Sort(want)
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if !slices.Equal(got, want) || !slices.Contains(got, "probe-config-get.1") {
		t.Errorf("man --install writes %q, want %q", got, want)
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

// TestNewManCmd_TakesManyWordsOrOneDirectory pins that only a command's name has many words.
//
// A second directory is refused, and nothing is installed.
func TestNewManCmd_TakesManyWordsOrOneDirectory(t *testing.T) {

	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
	root.SetArgs([]string{"--silent", "man", "config", "get", "nosuch"})
	const unknown = `unknown command "nosuch" for "probe config get"`
	if err := root.Execute(); err == nil || !strings.HasPrefix(err.Error(), unknown) {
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

// --- commandNamed ---

// TestCommandNamed_TakesTheWholeName pins that a name has one word for each level, and no word too many.
//
// So every page that `man --install` writes can be displayed too.
func TestCommandNamed_TakesTheWholeName(t *testing.T) {

	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})

	for name, want := range map[string]string{
		"":           "probe",
		"version":    "probe version",
		"config get": "probe config get",
	} {
		found, err := commandNamed(root, strings.Fields(name))
		if err != nil {
			t.Errorf("%q: %v", name, err)
		} else if found.CommandPath() != want {
			t.Errorf("%q names %s, want %s", name, found.CommandPath(), want)
		}
	}

	for name, group := range map[string]string{
		"nosuch":            "probe",
		"config nosuch":     "probe config",
		"config get nosuch": "probe config get",
	} {
		found, err := commandNamed(root, strings.Fields(name))
		if err == nil {
			t.Errorf("%q names %s, want no command", name, found.CommandPath())
		} else if want := `unknown command "nosuch" for "` + group + `"`; !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q gives %q, want it to start with %q", name, err, want)
		}
	}
}
