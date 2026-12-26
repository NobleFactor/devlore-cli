// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// helpRecipe is what `make help` runs. The tests run the same program, without make.
const helpRecipe = "\tawk -f scripts/Show-MakeHelp.awk $(MAKEFILE_LIST)"

var (
	// helpPath is the program that prints the help.
	helpPath = filepath.Join("..", "..", "scripts", "Show-MakeHelp.awk")

	// internalTargets are the targets that only the Makefile's own rules ask for, so nobody has to find them.
	internalTargets = []string{
		"$(GENERATED)", "$(NO_PROVIDERS)", "$(PLATFORM_BUILDS)", "$(SLASHED)",
		"FORCE", "build/generated/star", "build/star", "committed-code", "other-star",
	}

	// makefilePath is the repository's Makefile.
	makefilePath = filepath.Join("..", "..", "Makefile")

	// manualPath is the Makefile's manual, which `make help-full` shows.
	manualPath = filepath.Join("..", "..", "docs", "devlore-cli.1")

	// ruleLine matches the first line of a rule. It captures the rule's targets, and all that follows their colon.
	ruleLine = regexp.MustCompile(`^(\w[\w./%-]*(?: [\w./%-]+)*|\$\(\w+\)):(.*)$`)

	// variableLine matches the definition of a variable that someone can give, and captures its name.
	variableLine = regexp.MustCompile(`^(\w+) \?=`)
)

// helpEntries lists the targets that `make help` shows.
//
// Parameters:
//   - `t`: the test, which is skipped where awk isn't installed, and stops when awk fails.
//
// Returns:
//   - `[]string`: each target after its heading, as `Test: cover`.
func helpEntries(t *testing.T) []string {

	t.Helper()

	awk, err := exec.LookPath("awk")
	if err != nil {
		t.Skip("awk isn't installed")
	}
	output, err := exec.CommandContext(t.Context(), awk, "-f", helpPath, makefilePath).Output()
	if err != nil {
		t.Fatalf("awk -f %s: %v", helpPath, err)
	}

	var entries []string
	heading := ""
	for line := range strings.Lines(string(output)) {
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

// --- Help ---

// TestHelp_ShowsEveryTarget proves that `make help` shows every target that someone runs.
func TestHelp_ShowsEveryTarget(t *testing.T) {

	if !slices.Contains(linesOf(t, makefilePath), helpRecipe) {
		t.Errorf("the Makefile has no recipe line %q, which is what this test runs", helpRecipe)
	}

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
