// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package main

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	// alwaysRuns matches a recipe that make runs in a dry run too: one that starts with a plus sign, or calls make.
	alwaysRuns = regexp.MustCompile(`^[ \t@-]*\+|\$[({]MAKE[)}]`)

	// internalTargets are the targets that only the Makefile's own rules ask for, so nobody has to find them.
	internalTargets = []string{
		"$(EMPTY_FILES)", "$(GENERATED)", "$(NO_PROVIDERS)", "$(PLATFORM_BUILDS)", "$(SLASHED)", "build/generated/star",
		"build/star", "ci-only", "committed-code", "committed-files", "host-build", "other-star",
	}

	// makeCall matches a command that runs make for some targets, and does nothing else.
	makeCall = regexp.MustCompile(`^\$[({]MAKE[)}]( [\w=-]+)+$`)

	// makefilePath is the repository's Makefile.
	makefilePath = filepath.Join("..", "..", "Makefile")

	// manualPath is the Makefile's manual, which `make help-full` shows.
	manualPath = filepath.Join("..", "..", "docs", "devlore-cli.1")

	// recipeLine matches the line before a recipe in make's list of its rules, and captures the recipe's first line.
	recipeLine = regexp.MustCompile(`^# {2}recipe to execute \(from .*, line (\d+)\):$`)

	// ruleLine matches the first line of a rule. It captures the rule's targets, and all that follows their colon.
	ruleLine = regexp.MustCompile(`^(\w[\w./%-]*(?: [\w./%-]+)*|\$\(\w+\)):(.*)$`)

	// variableLine matches the definition of a variable that someone can give, and captures its name.
	variableLine = regexp.MustCompile(`^(\w+) \?=`)
)

// region HELPER FUNCTIONS

// dryRunCommands lists the commands that make runs even in a dry run, the calls of make itself left out.
//
// make runs a recipe that starts with a plus sign, or that calls make. Because the Makefile has .ONESHELL, it runs all
// of that recipe, whatever else is in it.
//
// Parameters:
//   - `t`: the test, which stops when make fails, or has no recipe.
//   - `folder`: the folder of a Makefile with .ONESHELL and a target `help`.
//
// Returns:
//   - `[]string`: each command after its recipe's first line, as `line 12: touch file`.
func dryRunCommands(t *testing.T, folder string) []string {

	t.Helper()

	// make knows best where a recipe ends. A blank line, for one, doesn't end it.
	recipes := map[string][]string{}
	recipe, continued := "", false
	for line := range strings.Lines(runMake(t, folder, "--dry-run", "--print-data-base", "help")) {
		line = strings.TrimRight(line, "\r\n")
		command, found := strings.CutPrefix(line, "\t")
		match := recipeLine.FindStringSubmatch(line)
		switch {
		case recipe != "" && continued:
			recipes[recipe][len(recipes[recipe])-1] += "\n" + line
		case match != nil: // Each target of a rule shows the recipe again.
			recipe, recipes[match[1]] = match[1], nil
		case recipe != "" && found:
			recipes[recipe] = append(recipes[recipe], command)
		default:
			recipe = ""
		}
		continued = strings.HasSuffix(line, `\`)
	}
	if len(recipes) == 0 {
		t.Fatalf("make shows no recipe of the Makefile in %s", folder)
	}

	var run []string
	for _, line := range slices.Sorted(maps.Keys(recipes)) {
		if !alwaysRuns.MatchString(strings.Join(recipes[line], "\n")) {
			continue
		}
		for _, command := range recipes[line] {
			if !makeCall.MatchString(command) && !strings.HasPrefix(command, "#") {
				run = append(run, "line "+line+": "+command)
			}
		}
	}
	return run
}

// helpEntries lists the targets that `make help` shows.
//
// Parameters:
//   - `t`: the test, which stops when make fails.
//
// Returns:
//   - `[]string`: each target after its heading, as `Test: cover`.
func helpEntries(t *testing.T) []string {

	t.Helper()

	var entries []string
	heading := ""
	for line := range strings.Lines(runMake(t, filepath.Dir(makefilePath), "help")) {
		line = strings.TrimRight(line, "\r\n")
		if entry, found := strings.CutPrefix(line, "  "); found {
			target, _, _ := strings.Cut(entry, " ")
			entries = append(entries, heading+": "+target)
		} else if line != "" {
			heading = line
		}
	}
	return entries
}

// linesOf returns the lines of a file.
//
// Parameters:
//   - `t`: the test, which stops when the file can't be read.
//   - `path`: the file.
//
// Returns:
//   - `[]string`: its lines, without the ends that Windows or another system gives them.
func linesOf(t *testing.T, path string) []string {

	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
}

// manualEntries lists what someone can give to make, as the manual documents it.
//
// Parameters:
//   - `t`: the test, which stops when the manual can't be read.
//
// Returns:
//   - `[]string`: each target in the form that [helpEntries] gives it, and each variable as `Variables: STAR`.
func manualEntries(t *testing.T) []string {

	t.Helper()

	var entries []string
	section, heading := "", ""
	for _, line := range linesOf(t, manualPath) {
		if text, found := strings.CutPrefix(line, ".Sh "); found {
			section, heading = text, "Variables"
		}
		if text, found := strings.CutPrefix(line, ".Ss "); found {
			heading = text
		}

		item, found := strings.CutPrefix(line, ".It ")
		if !found || section != "TARGETS" && section != "VARIABLES" {
			continue
		}
		// An item is a macro, then the names it documents: `Cm lint , lint-all`.
		_, names, _ := strings.Cut(strings.ReplaceAll(item, " Ns Ar VARIABLE", "%"), " ")
		for name := range strings.SplitSeq(names, " , ") {
			entries = append(entries, heading+": "+name)
		}
	}
	return entries
}

// publicTargets lists the targets that someone runs, from the Makefile's rules.
//
// Parameters:
//   - `t`: the test, which stops when the Makefile can't be read.
//
// Returns:
//   - `[]string`: each target. A rule whose targets are in a variable gives the names in its help comment, or the
//     variable, when it has no such comment.
func publicTargets(t *testing.T) []string {

	t.Helper()

	var targets []string
	for _, line := range linesOf(t, makefilePath) {
		match := ruleLine.FindStringSubmatch(line)
		if len(match) == 0 || strings.Contains(line, ":=") || slices.Contains(internalTargets, match[1]) {
			continue // It is no rule, or it only sets a variable, or nobody has to find it.
		}
		names := match[1]
		if _, help, found := strings.Cut(match[2], "## "); found && strings.HasPrefix(names, "$") {
			names, _, _ = strings.Cut(strings.ReplaceAll(help, ", ", " "), ": ")
		}
		targets = append(targets, strings.Fields(names)...)
	}
	return targets
}

// runMake runs make in a folder.
//
// Parameters:
//   - `t`: the test, which stops when make fails.
//   - `folder`: the Makefile's folder.
//   - `arguments`: make's options and targets.
//
// Returns:
//   - `string`: what make and its commands print, without their messages.
func runMake(t *testing.T, folder string, arguments ...string) string {

	t.Helper()

	// GNU make is gmake on a Mac, whose own make is too old for this Makefile.
	program, err := exec.LookPath("gmake")
	if err != nil {
		program = "make"
	}
	arguments = append([]string{"--directory", folder, "--no-print-directory"}, arguments...)
	command := exec.CommandContext(t.Context(), program, arguments...)
	// The make that runs this test has options of its own, and they aren't for this one. In C, make speaks English.
	command.Env = append(os.Environ(), "MAKEFLAGS=", "LC_ALL=C")
	var problems, output strings.Builder
	command.Stderr, command.Stdout = &problems, &output
	if err := command.Run(); err != nil {
		t.Fatalf("%s: %v\n%s", command, err, &problems)
	}
	return output.String()
}

// endregion

// --- Dry run ---

// TestDryRun_FindsEachCommand proves that dryRunCommands lists what a dry run runs, and nothing else.
//
// Each command of this Makefile leaves a file when make runs it.
func TestDryRun_FindsEachCommand(t *testing.T) {

	const makefile = `SHELL := bash
.ONESHELL:
help:
all: after-blank after-comment continued later-plus plain plus safe
after-blank:
	$(MAKE) help

	touch after-blank
after-comment:
	${MAKE} help
# This comment is the Makefile's.
	touch after-comment
continued:
	touch \
		continued
	$(MAKE) help
later-plus:
	touch later-plus
	+touch later-plus
plain:
	touch plain
plus:
	  @+touch plus
safe:
	# This comment is the shell's.
	$(MAKE) help
`
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "Makefile"), []byte(makefile), 0o600); err != nil {
		t.Fatal(err)
	}

	got := dryRunCommands(t, folder)
	want := []string{
		"line 10: touch after-comment", "line 14: touch \\\n\t\tcontinued", "line 23:   @+touch plus",
		"line 6: touch after-blank",
	}
	if !slices.Equal(got, want) {
		t.Errorf("a dry run runs\n%q, want\n%q", got, want)
	}

	runMake(t, folder, "--dry-run", "all")
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, entry := range entries {
		left = append(left, entry.Name())
	}
	if want := []string{"Makefile", "after-blank", "after-comment", "continued", "plus"}; !slices.Equal(left, want) {
		t.Errorf("a dry run left %v, want %v", left, want)
	}
}

// TestDryRun_RunsNoCommand proves that `make --dry-run` changes nothing.
//
// A recipe that calls make may do nothing else, because a dry run runs all of it. That of dist goes through several
// such recipes. The last command that it shows would write a file with the version in its name.
func TestDryRun_RunsNoCommand(t *testing.T) {

	folder := filepath.Dir(makefilePath)
	for _, command := range dryRunCommands(t, folder) {
		t.Errorf("a dry run runs a command of the Makefile, %s: give that command a target of its own", command)
	}
	if t.Failed() {
		return // The dry run of dist could run that command, in this checkout.
	}

	const version = "0.0.0-dry-run-of-dist"
	output := runMake(t, folder, "--dry-run", "dist", "VERSION="+version)
	if want := ">devlore-cli_" + version + "_checksums.txt"; !strings.Contains(output, want) {
		t.Errorf("the dry run of dist doesn't show the command that writes the checksums, with %s:\n%s", want, output)
	}
	for _, place := range []string{"", "build", "dist"} {
		written, err := filepath.Glob(filepath.Join(folder, place, "*"+version+"*"))
		if err != nil || len(written) > 0 {
			t.Errorf("the dry run of dist wrote %v (%v)", written, err)
		}
	}
}

// --- Help ---

// TestHelp_ShowsEveryTarget proves that `make help` shows every target that someone runs.
func TestHelp_ShowsEveryTarget(t *testing.T) {

	var shown []string
	for _, entry := range helpEntries(t) {
		_, target, _ := strings.Cut(entry, ": ")
		shown = append(shown, target)
	}
	for _, target := range publicTargets(t) {
		if !slices.Contains(shown, target) {
			t.Errorf("make help doesn't show %s: end the first line of its rule with `## <what it does>`", target)
		}
	}
}

// --- Manual ---

// TestManual_HasWhatMakeHas proves that the manual documents each target and variable, and none that is gone.
//
// A target also has to be under the same heading in the manual as in `make help`.
func TestManual_HasWhatMakeHas(t *testing.T) {

	inMake := helpEntries(t)
	for _, line := range linesOf(t, makefilePath) {
		if match := variableLine.FindStringSubmatch(line); match != nil {
			inMake = append(inMake, "Variables: "+match[1])
		}
	}
	inManual := manualEntries(t)

	for _, entry := range inMake {
		if !slices.Contains(inManual, entry) {
			t.Errorf("the Makefile has %q, and docs/devlore-cli.1 has no entry for it", entry)
		}
	}
	for _, entry := range inManual {
		if !slices.Contains(inMake, entry) {
			t.Errorf("docs/devlore-cli.1 has an entry for %q, which the Makefile doesn't have", entry)
		}
	}
}

// TestManual_PassesMandocLint proves that mandoc has no warning about the manual.
//
// CI runs it on macOS, which has mandoc.
func TestManual_PassesMandocLint(t *testing.T) {

	mandoc, err := exec.LookPath("mandoc")
	if err != nil {
		t.Skip("mandoc isn't installed")
	}

	lint := exec.CommandContext(t.Context(), mandoc, "-T", "lint", "-W", "warning", manualPath)
	if output, err := lint.CombinedOutput(); err != nil {
		t.Errorf("mandoc -T lint -W warning: %v\n%s", err, output)
	}
}
