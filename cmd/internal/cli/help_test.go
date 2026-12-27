// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/internal/devlore"
)

// --- NewHelpCmd ---

// TestNewHelpCmd_ShowsWhatTheFlagShows pins that help on a command prints what the command's `--help` prints.
//
// The command's name has one word for each level, and the flags that every command takes are flags here too, before the
// name and after it.
func TestNewHelpCmd_ShowsWhatTheFlagShows(t *testing.T) {

	withoutPages(t)

	for line, same := range map[string]string{
		"help":                          "--help",
		"help version":                  "version --help",
		"help config get":               "config get --help",
		"help --help":                   "help help",
		"--silent help config get":      "config get --help",
		"help --silent config get":      "config get --help",
		"help config get --output json": "config get --help",
	} {
		got, err := runHelp(t, strings.Fields(line)...)
		if err != nil {
			t.Errorf("probe %s: %v", line, err)
			continue
		}
		want, err := runHelp(t, strings.Fields(same)...)
		if err != nil {
			t.Fatalf("probe %s: %v", same, err)
		}
		if got != want {
			t.Errorf("probe %s shows\n%s\nwant what probe %s shows\n%s", line, got, same, want)
		}
	}
}

// TestNewHelpCmd_RefusesAnUnknownName pins that neither `help` nor `man` answers with the page of another command.
//
// They refuse the name as the program itself does: with the names that are close to it, and with the help to read. They
// do so before anything reads the configuration, which can't make the name right, so a broken file doesn't get in the
// way.
func TestNewHelpCmd_RefusesAnUnknownName(t *testing.T) {

	withoutPages(t)
	writeFile(t, filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "devlore", "config.yaml"), "model: [unclosed")

	for name, want := range map[string]string{
		"nosuch":        `unknown command "nosuch" for "probe"` + "\nRun 'probe --help' for usage.",
		"config nosuch": `unknown command "nosuch" for "probe config"` + "\nRun 'probe config --help' for usage.",
		"config get nosuch": `unknown command "nosuch" for "probe config get"` +
			"\nRun 'probe config get --help' for usage.",
		"confg": `unknown command "confg" for "probe"` +
			"\n\nDid you mean this?\n\tconfig\n\nRun 'probe --help' for usage.",
	} {
		for _, command := range []string{"help", "man"} {
			got, err := runHelp(t, append([]string{command}, strings.Fields(name)...)...)
			if err == nil || err.Error() != want {
				t.Errorf("%s %s gives\n%v\nwant\n%s", command, name, err, want)
			} else if code := ExitCode(err); code != ExitUsage {
				t.Errorf("%s %s exits %d, want %d", command, name, code, ExitUsage)
			}
			if got != "" {
				t.Errorf("%s %s prints a page all the same:\n%s", command, name, got)
			}
		}
	}
}

// TestNewHelpCmd_ReadsNoConfiguration pins that help works while the configuration is broken, as `--help` does.
//
// A reader may need it to repair the file.
func TestNewHelpCmd_ReadsNoConfiguration(t *testing.T) {

	withoutPages(t)
	writeFile(t, filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "devlore", "config.yaml"), "model: [unclosed")

	if _, err := runHelp(t, "man", "--install"); err == nil {
		t.Fatal("a command that reads the configuration accepts the broken file, so this test proves nothing")
	}
	want, err := runHelp(t, "config", "edit", "--help")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := runHelp(t, "help", "config", "edit"); err != nil || got != want {
		t.Errorf("help config edit prints\n%s\nand gives %v, want\n%s", got, err, want)
	}
}

// TestNewHelpCmd_ShowsWhatManShows pins that help displays the page that `man` displays, once a user has installed it.
//
// It does so for the program and for a command, and it reports a `man` that fails. A script stands in for `man`, and
// keeps the page that it gets.
func TestNewHelpCmd_ShowsWhatManShows(t *testing.T) {

	if runtime.GOOS == "windows" {
		t.Skip("Windows has no man, and runs no script by that name")
	}
	withoutPages(t)
	setTerminals(t, os.Stdin, os.Stdout)
	shown := setMan(t, "#!/bin/sh\ncat \"$1\" > \"$PROBE_SHOWN\"\n")

	if _, err := runHelp(t, "--silent", "man", "--install"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "config get"} {
		var pages [2]string
		for i, command := range []string{"man", "help"} {
			out, err := runHelp(t, strings.Fields(command+" "+name)...)
			if err != nil || out != "" {
				t.Fatalf("%s %s prints %q and gives %v, want the page alone", command, name, out, err)
			}
			page, err := os.ReadFile(shown)
			if err != nil {
				t.Fatalf("%s %s displays no page: %v", command, name, err)
			}
			if err := os.Remove(shown); err != nil {
				t.Fatal(err)
			}
			pages[i] = string(page)
		}
		if pages[0] != pages[1] {
			t.Errorf("help %s displays\n%s\nwant what man displays\n%s", name, pages[1], pages[0])
		}
		if want := strings.TrimSpace("probe " + name); !strings.Contains(pages[0], want) {
			t.Errorf("the page doesn't name %s:\n%s", want, pages[0])
		}
	}

	setMan(t, "#!/bin/sh\nexit 3\n")
	if _, err := runHelp(t, "help", "config", "get"); err == nil {
		t.Error("help says nothing about a man that fails")
	}
}

// TestNewHelpCmd_PrintsTextWithoutAReader pins that help prints the text unless all that a page needs is there.
//
// That is the installed page, which is a file, `man`, and a terminal on both sides. The text is what the flag prints,
// so a script that pipes the help gets it.
func TestNewHelpCmd_PrintsTextWithoutAReader(t *testing.T) {

	path := os.Getenv("PATH")
	for _, reader := range []struct {
		lacks     string
		page      string
		man       bool
		terminals []*os.File
	}{
		{"the page", "", true, []*os.File{os.Stdin, os.Stdout}},
		{"a file for the page", "folder", true, []*os.File{os.Stdin, os.Stdout}},
		{"man", "file", false, []*os.File{os.Stdin, os.Stdout}},
		{"a terminal", "file", true, nil},
		{"a terminal to read from", "file", true, []*os.File{os.Stdout}},
		{"a terminal to write to", "file", true, []*os.File{os.Stdin}},
	} {
		t.Run("without "+reader.lacks, func(t *testing.T) {

			withoutPages(t)
			setTerminals(t, reader.terminals...)
			t.Setenv("PATH", path)
			shown := setMan(t, "#!/bin/sh\ntouch \"$PROBE_SHOWN\"\n")
			if !reader.man {
				t.Setenv("PATH", t.TempDir())
			}
			switch page := devlore.ManPath("probe-config-get.1"); reader.page {
			case "file":
				writeFile(t, page, "")
			case "folder":
				writeFile(t, filepath.Join(page, "file"), "")
			}

			want, err := runHelp(t, "config", "get", "--help")
			if err != nil {
				t.Fatal(err)
			}
			if got, err := runHelp(t, "help", "config", "get"); err != nil || got != want {
				t.Errorf("help prints\n%s\nand gives %v, want\n%s", got, err, want)
			}
			if _, err := os.Stat(shown); !os.IsNotExist(err) {
				t.Errorf("help runs man all the same: %v", err)
			}
		})
	}
}

// --- Shared help ---

// TestSharedHelp_ExamplesNameCommands pins that the examples of `help` and `man` name commands that every program has.
//
// Their usage says that they take a name of any number of words.
func TestSharedHelp_ExamplesNameCommands(t *testing.T) {

	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
	root.InitDefaultHelpCmd()

	for _, name := range []string{"help", "man"} {
		cmd, err := commandNamed(root, []string{name})
		if err != nil {
			t.Fatal(err)
		}
		if want := name + " [<command>...]"; cmd.Use != want {
			t.Errorf("the usage of %s is %q, want %q", name, cmd.Use, want)
		}
		examples := regexp.MustCompile(`(?m)^ {2}probe `+name+` ([a-z ]*[a-z])`).FindAllStringSubmatch(cmd.Long, -1)
		if len(examples) == 0 {
			t.Errorf("the help of %s has no example that names a command", name)
		}
		for _, example := range examples {
			if _, err := commandNamed(root, strings.Fields(example[1])); err != nil {
				t.Errorf("%q: %v", example[0], err)
			}
		}
	}
}

// region HELPER FUNCTIONS

// runHelp runs a program built on the shared root, and returns what it writes to stdout.
//
// Parameters:
//   - `t`: the test harness.
//   - `args`: the command line after the program's name.
//
// Returns:
//   - `string`: the output.
//   - `error`: what the program refuses.
func runHelp(t *testing.T, args ...string) (string, error) {

	t.Helper()

	var out bytes.Buffer
	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe", Version: "1.0.0"})
	root.SetOut(&out)
	root.SetArgs(args)
	err := root.Execute()

	return out.String(), err
}

// withoutPages gives the test a data folder of its own, with no man page in it.
//
// Parameters:
//   - `t`: the test harness.
func withoutPages(t *testing.T) {

	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

// setTerminals makes the files that it names terminals for the rest of the test, and every other file none.
//
// Parameters:
//   - `t`: the test harness.
//   - `terminals`: the files.
func setTerminals(t *testing.T, terminals ...*os.File) {

	t.Helper()
	previous := isTerminal
	t.Cleanup(func() { isTerminal = previous })
	isTerminal = func(file *os.File) bool { return slices.Contains(terminals, file) }
}

// setMan puts a script in the place of `man` for the rest of the test.
//
// Parameters:
//   - `t`: the test harness.
//   - `script`: the script. It finds the path of a file that it may write in `PROBE_SHOWN`.
//
// Returns:
//   - `string`: that path. No file is there yet.
func setMan(t *testing.T, script string) string {

	t.Helper()
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "man"), script)
	writeFile(t, filepath.Join(bin, "man.exe"), "")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	shown := filepath.Join(bin, "shown")
	t.Setenv("PROBE_SHOWN", shown)
	return shown
}

// writeFile writes a file that the test may run, and the folders above it.
//
// Parameters:
//   - `t`: the test harness.
//   - `path`: the file.
//   - `content`: what it holds.
func writeFile(t *testing.T, path, content string) {

	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
}

// endregion
