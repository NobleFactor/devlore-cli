// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package scenario

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
)

// TestCommandLineScenario runs each program as a script would, and checks its exit code and both of its streams.
//
// The tests in cmd/internal/cli pin the convention, but they call functions, so a program whose main exits with another
// code would pass them (#884). What a program writes before it has parsed its arguments shows only when one starts from
// nothing (#828). cmd/devlore-test checks its own program for the same.
func TestCommandLineScenario(t *testing.T) {

	if os.Getenv("DEVLORE_SCENARIO_RUN") == "" {
		t.Skip("scenario runs under make test-scenario (DEVLORE_SCENARIO_RUN=1)")
	}

	for _, tool := range selfInstallTools {
		t.Run(tool, func(t *testing.T) {

			binary := toolBinary(t, tool)
			environment := sandboxEnvironment(t.TempDir())

			t.Run("exit codes", func(t *testing.T) { checkExitCodes(t, binary, environment) })
			t.Run("output flags", func(t *testing.T) { checkOutputFlags(t, binary, environment) })
			t.Run("narration", func(t *testing.T) { checkNarration(t, binary, environment) })
			if tool == "lore" {
				t.Run("an empty search", func(t *testing.T) { checkEmptySearch(t, binary, environment) })
			}
		})
	}
}

// region HELPER FUNCTIONS

// checkExitCodes runs command lines that the program cannot run, and one that it can, and checks each exit code.
//
// Parameters:
//   - `t`: the test harness.
//   - `binary`: the executable to run.
//   - `environment`: the subprocess environment.
func checkExitCodes(t *testing.T, binary string, environment []string) {

	t.Helper()

	const missing, unknown = "no-such-file.yaml", "no-such-rendering"
	for _, line := range []struct {
		name string
		args []string
		want int
	}{
		{"an unknown flag", []string{"--no-such-flag"}, cli.ExitUsage},
		{"an unknown command", []string{"no-such-command"}, cli.ExitUsage},
		{"a verb that a group lacks", []string{"config", "no-such-verb"}, cli.ExitUsage},
		{"an unknown rendering", []string{"version", "--output", unknown}, cli.ExitUsage},
		{"an unknown configuration key", []string{"config", "get", "no-such-key"}, cli.ExitDataErr},
		{"a command that succeeds", []string{"version"}, cli.ExitOK},
		{"help on a command", []string{"help", "config", "get"}, cli.ExitOK},
		{"help after a flag", []string{"--silent", "help", "config", "get"}, cli.ExitOK},
		{"help without a configuration to read", []string{"--config", missing, "help", "config", "get"}, cli.ExitOK},
		{"help on an unknown command", []string{"help", "no-such-command"}, cli.ExitUsage},
		{"help on an unknown verb", []string{"help", "config", "no-such-verb"}, cli.ExitUsage},
		{"help with an unknown rendering", []string{"help", "--output", unknown}, cli.ExitOK},
		{"--help with an unknown rendering", []string{"config", "get", "--help", "--output", unknown}, cli.ExitOK},
		{"a group with an unknown rendering", []string{"config", "--output", unknown}, cli.ExitOK},
		{"--version with an unknown rendering", []string{"--version", "--output", unknown}, cli.ExitOK},
		{"man on an unknown command", []string{"--config", missing, "man", "no-such-command"}, cli.ExitUsage},
	} {
		if code, _, stderr := runApart(t, binary, environment, line.args...); code != line.want {
			t.Errorf("%s exits %d, want %d:\n%s", line.name, code, line.want, stderr)
		}
	}
}

// checkOutputFlags checks that the program honors each flag of the common set.
//
// These are `--output`, `--jq`, `--filter` and `--store`. The store is one this test writes: a run index that records
// one definition, which no other store holds.
//
// Parameters:
//   - `t`: the test harness.
//   - `binary`: the executable to run.
//   - `environment`: the subprocess environment.
func checkOutputFlags(t *testing.T, binary string, environment []string) {

	t.Helper()

	const checksum = "sha256:1111111111111111111111111111111111111111111111111111111111111111"

	store := t.TempDir()
	entry, err := json.Marshal(cli.IndexEntry{
		Event: cli.IndexEventGraph, Tool: "lore", Scope: "Home", GraphChecksum: checksum,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "index.ndjson"), append(entry, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	list := []string{"workflow", "list", "--tool", "lore", "--store", store}
	for _, line := range []struct {
		name string
		args []string
		want string
	}{
		{"--jq", []string{"version", "--jq", ".os", "--output", "value"}, runtime.GOOS},
		{"--output none", []string{"version", "--output", "none"}, ""},
		{"--store", append(list, "--jq", ".[].definition", "--output", "value"), checksum},
		{"--filter that matches", append(list, "--filter", "scope=Home", "--jq", "length"), "1"},
		{"--filter that matches nothing", append(list, "--filter", "scope=System", "--jq", "length"), "0"},
	} {
		code, stdout, stderr := runApart(t, binary, environment, line.args...)
		if got := strings.TrimSpace(stdout); code != cli.ExitOK || got != line.want {
			t.Errorf("%s: exits %d and gives %q, want %d and %q:\n%s",
				line.name, code, got, cli.ExitOK, line.want, stderr)
		}
	}
}

// checkNarration checks that narration never reaches stdout, whatever the rendering, and that `--silent` stops it.
//
// `--verbose` has every program say which configuration file it read, once it has parsed its arguments, so each run has
// something to keep off stdout. A narrator can write text with no prefix, so the check is not for a prefix: stdout has
// to be the same, byte for byte, with the narration and without it. That is the fifth invariant of the convention
// (10-command-line-interface.md §14).
//
// Parameters:
//   - `t`: the test harness.
//   - `binary`: the executable to run.
//   - `environment`: the subprocess environment.
func checkNarration(t *testing.T, binary string, environment []string) {

	t.Helper()

	const narrated = "Using config:"

	for _, rendering := range []string{
		"csv", "json", "list", "markdown", "none", "table", "template={{.os}}", "terminal", "value", "yaml",
	} {
		line := []string{"version", "--verbose", "--output", rendering}

		code, silent, stderr := runApart(t, binary, environment, append(line, "--silent")...)
		if code != cli.ExitOK || stderr != "" {
			t.Errorf("--output %s --silent exits %d, want %d, and writes to stderr:\n%s",
				rendering, code, cli.ExitOK, stderr)
		}
		if (silent == "") != (rendering == "none") {
			t.Errorf("--output %s --silent gives the result %q", rendering, silent)
		}

		code, stdout, stderr := runApart(t, binary, environment, line...)
		if code != cli.ExitOK || !strings.Contains(stderr, narrated) {
			t.Errorf("--output %s exits %d, want %d, and stderr has no %q, so this proves nothing:\n%s",
				rendering, code, cli.ExitOK, narrated, stderr)
		}
		if stdout != silent {
			t.Errorf("--output %s: narration changes the result to\n%s\nfrom\n%s", rendering, stdout, silent)
		}
	}
}

// checkEmptySearch checks that a search which finds nothing still gives a script its result, an empty list.
//
// It tells a person so on stderr alone. The sandbox has no registry, so no package can match.
//
// Parameters:
//   - `t`: the test harness.
//   - `binary`: the executable to run, lore's.
//   - `environment`: the subprocess environment.
func checkEmptySearch(t *testing.T, binary string, environment []string) {

	t.Helper()

	search := []string{"search", "no-such-package", "--lore-only"}
	for _, line := range []struct {
		name string
		args []string
		want string
	}{
		{"--output json", []string{"--output", "json"}, "[]"},
		{"--jq length", []string{"--jq", "length", "--output", "value"}, "0"},
		{"--output none", []string{"--output", "none"}, ""},
	} {
		code, stdout, stderr := runApart(t, binary, environment, slices.Concat(search, line.args)...)
		if got := strings.TrimSpace(stdout); code != cli.ExitOK || got != line.want {
			t.Errorf("%s: exits %d and gives %q, want %d and %q:\n%s",
				line.name, code, got, cli.ExitOK, line.want, stderr)
		}
		if !strings.Contains(stderr, "No packages found") {
			t.Errorf("%s: stderr doesn't say that nothing was found:\n%s", line.name, stderr)
		}
	}
}

// runApart runs the binary with the controlled environment and returns its exit code and its two streams.
//
// Parameters:
//   - `t`: the test harness, failed when the binary does not start.
//   - `binary`: the executable to run.
//   - `environment`: the subprocess environment.
//   - `args`: the command arguments.
//
// Returns:
//   - `code`: the exit code.
//   - `stdout`: everything the program wrote to stdout.
//   - `stderr`: everything the program wrote to stderr.
func runApart(t *testing.T, binary string, environment []string, args ...string) (code int, stdout, stderr string) {

	t.Helper()

	cmd := exec.CommandContext(t.Context(), binary, args...) //nolint:gosec // G204: a binary that we built
	cmd.Env = environment

	var result, narration bytes.Buffer
	cmd.Stdout = &result
	cmd.Stderr = &narration

	var exited *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exited) {
		t.Fatalf("%s did not start: %v", binary, err)
	}

	return cmd.ProcessState.ExitCode(), result.String(), narration.String()
}

// endregion
