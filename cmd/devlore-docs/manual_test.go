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

var (
	// internalTargets are the targets that only the Makefile's own rules ask for, so nobody has to find them.
	internalTargets = []string{"$(STAR)", "FORCE", "build/star", "committed-code"}

	// makefilePath is the repository's Makefile.
	makefilePath = filepath.Join("..", "..", "Makefile")

	// manualPath is the Makefile's manual, which `make help-full` shows.
	manualPath = filepath.Join("..", "..", "docs", "devlore-cli.1")

	// ruleLine matches the first line of a rule. It captures the rule's targets, and all that follows their colon.
	ruleLine = regexp.MustCompile(`^(\w[\w./%-]*(?: [\w./%-]+)*|\$\(\w+\)):(.*)$`)

	// variableLine matches the definition of a variable that someone can give, and captures its name.
	variableLine = regexp.MustCompile(`^(\w+) \?=`)
)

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

// makefileEntries lists what someone can give to make, as the Makefile defines it.
//
// Parameters:
//   - `t`: the test, which stops when the Makefile can't be read.
//
// Returns:
//   - `entries`: each target after its heading, as `Test: cover`, and each variable, as `Variables: STAR`.
//   - `withoutHelp`: the targets that `make help` leaves out, because they have no help comment.
func makefileEntries(t *testing.T) (entries, withoutHelp []string) {

	t.Helper()

	heading := ""
	for _, line := range linesOf(t, makefilePath) {
		if text, found := strings.CutPrefix(line, "##@ "); found {
			heading = text
		}
		if match := variableLine.FindStringSubmatch(line); match != nil {
			entries = append(entries, "Variables: "+match[1])
		}

		match := ruleLine.FindStringSubmatch(line)
		if len(match) == 0 || strings.Contains(line, ":=") {
			continue // It is no rule, or it only sets a variable.
		}
		_, help, hasHelp := strings.Cut(match[2], "## ")
		for target := range strings.FieldsSeq(match[1]) {
			if slices.Contains(internalTargets, target) {
				continue
			}
			if !hasHelp {
				withoutHelp = append(withoutHelp, target)
			} else if strings.HasPrefix(target, "$") {
				target, _, _ = strings.Cut(help, ": ")
			}
			entries = append(entries, heading+": "+target)
		}
	}
	return entries, withoutHelp
}

// manualEntries lists what someone can give to make, as the manual documents it.
//
// Parameters:
//   - `t`: the test, which stops when the manual can't be read.
//
// Returns:
//   - `[]string`: the targets and the variables, in the form that [makefileEntries] gives them.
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

// --- Makefile ---

// TestMakefile_HasAHelpCommentForEveryTarget proves that `make help` shows every target that someone runs.
func TestMakefile_HasAHelpCommentForEveryTarget(t *testing.T) {

	_, withoutHelp := makefileEntries(t)
	for _, target := range withoutHelp {
		t.Errorf("the Makefile's rule for %s has no help comment: end its first line with `## <what it does>`", target)
	}
}

// --- Manual ---

// TestManual_HasWhatTheMakefileHas proves that the manual documents each target and variable, and none that is gone.
//
// A target also has to be under the same heading in the manual as in `make help`.
func TestManual_HasWhatTheMakefileHas(t *testing.T) {

	inMakefile, _ := makefileEntries(t)
	inManual := manualEntries(t)

	for _, entry := range inMakefile {
		if !slices.Contains(inManual, entry) {
			t.Errorf("the Makefile has %q, and docs/devlore-cli.1 has no entry for it", entry)
		}
	}
	for _, entry := range inManual {
		if !slices.Contains(inMakefile, entry) {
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
