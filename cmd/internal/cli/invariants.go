// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// CommonSetFlagNames are the four flags the shared root puts on every command of every program
// (10-command-line-interface.md §4): a subcommand inherits all four and defines none.
var CommonSetFlagNames = []string{"filter", "jq", "output", "store"}

// ReservedOutputFlagNames are the names no command may bind for itself: the common set, and the two the
// convention bans outright (§4, §14). Cobra lets a leaf shadow an inherited flag silently, which is how
// `star devlore actions generate -o json` once meant a directory.
var ReservedOutputFlagNames = []string{"filter", "format", "jq", "json", "output", "store"}

// resultImportPath is the package only [sharedPackage] may import: every rendering goes through [BuildPipeline], so a
// second importer is a second convention.
const resultImportPath = "github.com/NobleFactor/devlore-cli/pkg/result"

// sharedPackage is where the programs' one rendering is built, as a path from the repository's root.
const sharedPackage = "cmd/internal/cli"

// runtimeResultFiles are the two importers of [resultImportPath] outside [sharedPackage] that are not a second
// convention, as paths from the repository's root. They carry the runtime environment's own result channel, which the
// control plane keeps for what a command it runs writes (2.7-control-plane.md). No program renders a command's result
// through it.
var runtimeResultFiles = []string{"pkg/op/runtime_environment.go", "pkg/process/runner.go"}

// CheckNoOwnOutputFlag walks the command tree beneath root and reports three shapes: a subcommand that
// defines a flag whose long name or shorthand an ancestor's persistent flags already carry -- cobra
// calls the long-name case an override and says nothing, and panics on the shorthand case the first
// time the command runs; neither is protection, this is (ruled 2026-09-03) -- a command that binds one
// of [ReservedOutputFlagNames] on itself, and a subcommand that does not inherit all of
// [CommonSetFlagNames] from the root. An empty result is the invariant holding.
//
// It reads each command's raw flag sets rather than cobra's merged views, because the merged views are
// what panics on a shorthand collision; a flag that is the very ancestor flag, merged in earlier, is told
// from a shadow by identity.
//
// Parameters:
//   - `root`: the program's root command.
//
// Returns:
//   - `[]string`: one line per violation, naming the command path and the flag.
func CheckNoOwnOutputFlag(root *cobra.Command) []string {

	var violations []string
	var walk func(cmd *cobra.Command, inherited *pflag.FlagSet)
	walk = func(cmd *cobra.Command, inherited *pflag.FlagSet) {
		for _, sub := range cmd.Commands() {
			violations = append(violations, checkCommandFlags(sub, inherited)...)
			walk(sub, inheritedBelow(sub, inherited))
		}
	}
	walk(root, root.PersistentFlags())

	return violations
}

// checkCommandFlags reports one command's violations against the flags it inherits: shadows, reserved
// names, a private -o where no -o is inherited, and any of the four it does not inherit.
//
// Parameters:
//   - `cmd`: the command.
//   - `inherited`: every persistent flag its ancestors carry.
//
// Returns:
//   - `[]string`: one line per violation.
func checkCommandFlags(cmd *cobra.Command, inherited *pflag.FlagSet) []string {

	var violations []string
	own := ownFlags(cmd)
	own.VisitAll(func(local *pflag.Flag) {
		reportShadow(&violations, cmd, local, inherited)
	})
	for _, name := range ReservedOutputFlagNames {
		if local := own.Lookup(name); local != nil && inherited.Lookup(name) != local {
			violations = append(violations,
				fmt.Sprintf("%s binds --%s itself; the common set owns that name", cmd.CommandPath(), name))
		}
	}
	if local := own.ShorthandLookup("o"); local != nil && inherited.ShorthandLookup("o") == nil {
		violations = append(violations,
			fmt.Sprintf("%s binds -o itself, as --%s; -o is --output", cmd.CommandPath(), local.Name))
	}
	for _, name := range CommonSetFlagNames {
		if inherited.Lookup(name) == nil {
			violations = append(violations, fmt.Sprintf("%s does not inherit --%s from the root", cmd.CommandPath(), name))
		}
	}

	return violations
}

// inheritedBelow is the flag set a command's children inherit: what it inherits, plus its own persistent
// flags where they do not collide.
//
// Parameters:
//   - `cmd`: the command.
//   - `inherited`: what it inherits itself.
//
// Returns:
//   - `*pflag.FlagSet`: the set its children see.
func inheritedBelow(cmd *cobra.Command, inherited *pflag.FlagSet) *pflag.FlagSet {

	next := pflag.NewFlagSet(cmd.CommandPath(), pflag.ContinueOnError)
	next.AddFlagSet(inherited)
	cmd.PersistentFlags().VisitAll(func(flag *pflag.Flag) {
		if next.Lookup(flag.Name) == nil && (flag.Shorthand == "" || next.ShorthandLookup(flag.Shorthand) == nil) {
			next.AddFlag(flag)
		}
	})

	return next
}

// ownFlags returns the flags a command defines itself, local and persistent, read from the raw sets so
// nothing is merged. A flag merged in earlier by cobra is the ancestor's own *pflag.Flag and is not a
// definition of this command's.
//
// Parameters:
//   - `cmd`: the command.
//
// Returns:
//   - `*pflag.FlagSet`: the command's own flags.
func ownFlags(cmd *cobra.Command) *pflag.FlagSet {

	own := pflag.NewFlagSet(cmd.CommandPath(), pflag.ContinueOnError)
	cmd.Flags().VisitAll(func(flag *pflag.Flag) {
		if own.Lookup(flag.Name) == nil {
			own.AddFlag(flag)
		}
	})
	cmd.PersistentFlags().VisitAll(func(flag *pflag.Flag) {
		if own.Lookup(flag.Name) == nil {
			own.AddFlag(flag)
		}
	})

	return own
}

// reportShadow appends a violation when a command's own flag reuses the long name or the shorthand of a
// flag it inherits. The inherited flag merged into the command by cobra is the same *pflag.Flag and is
// not a shadow.
//
// Parameters:
//   - `violations`: the list being built.
//   - `cmd`: the command defining the flag.
//   - `local`: the flag it defines.
//   - `inherited`: every persistent flag its ancestors carry.
func reportShadow(violations *[]string, cmd *cobra.Command, local *pflag.Flag, inherited *pflag.FlagSet) {

	if taken := inherited.Lookup(local.Name); taken != nil && taken != local {
		*violations = append(*violations, fmt.Sprintf(
			"%s redefines --%s, which it inherits; cobra would let the local one win silently",
			cmd.CommandPath(), local.Name))
	}
	if local.Shorthand != "" {
		if taken := inherited.ShorthandLookup(local.Shorthand); taken != nil && taken != local && taken.Name != local.Name {
			*violations = append(*violations, fmt.Sprintf(
				"%s binds -%s as --%s, but -%s is --%s on an ancestor; cobra would panic when the command runs",
				cmd.CommandPath(), local.Shorthand, local.Name, local.Shorthand, taken.Name))
		}
	}
}

// CheckSharedSetOnRoot reports whether root carries the common set as the shared root binds it: all four
// flags present as persistent flags, each with the shared usage text, so a root that hand-rolled the set
// with the same names is still caught.
//
// Parameters:
//   - `root`: the program's root command.
//
// Returns:
//   - `[]string`: one line per missing or foreign flag.
func CheckSharedSetOnRoot(root *cobra.Command) []string {

	var violations []string
	for name, usage := range commonSetUsage {
		flag := root.PersistentFlags().Lookup(name)
		switch {
		case flag == nil:
			violations = append(violations, fmt.Sprintf("%s does not register --%s on its root", root.Name(), name))
		case flag.Usage != usage:
			violations = append(violations, fmt.Sprintf(
				"%s registers --%s with its own usage text; the set is the shared root's", root.Name(), name))
		}
	}
	slices.Sort(violations)

	return violations
}

// CheckGroupsTakeNoAction reports every command in the tree that has subcommands and an action of its own: a
// subcommand group is a noun, takes no action, and prints help when invoked bare (10-command-line-interface.md
// §3). `writ repo` once listed registrations when bare, so `repo` was both a noun and a verb, and a reader could
// not tell from the tree which commands act.
//
// Parameters:
//   - `root`: the program's root command; the root itself is exempt, since cobra runs its own help there.
//
// Returns:
//   - `[]string`: one line per group that acts, naming the command path.
func CheckGroupsTakeNoAction(root *cobra.Command) []string {

	var violations []string

	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, child := range cmd.Commands() {
			if child.HasSubCommands() && (child.Run != nil || child.RunE != nil) {
				violations = append(violations, fmt.Sprintf(
					"%s has subcommands and an action of its own; a group prints help", child.CommandPath()))
			}
			walk(child)
		}
	}
	walk(root)
	slices.Sort(violations)

	return violations
}

// NoPrivatePipeline parses every non-test Go file of a repository and reports each import of pkg/result outside
// [sharedPackage]: [BuildPipeline] is the one way to a rendering, and a second importer is a second convention
// (10-command-line-interface.md §14). [runtimeResultFiles] are exempt, and say why.
//
// It takes the root and not the directories, so that a package in a new place is read too. An exemption is one folder or
// one file, by its path from the root: a path that only ends the same is reported.
//
// Parameters:
//   - `root`: the repository's root.
//
// Returns:
//   - `[]string`: one line per importer, as `file:line: imports pkg/result`.
//   - `error`: a file that cannot be read or parsed.
func NoPrivatePipeline(root string) ([]string, error) {

	var violations []string
	above := filepath.ToSlash(filepath.Clean(root)) + "/"
	err := walkGoFiles([]string{root}, func(filename string, file *ast.File, fset *token.FileSet) {
		name := strings.TrimPrefix(filepath.ToSlash(filename), above)
		if inSharedPackage(root, filename) || slices.Contains(runtimeResultFiles, name) {
			return
		}
		for _, imp := range file.Imports {
			if importPath(imp) == resultImportPath {
				violations = append(violations,
					fmt.Sprintf("%s: imports pkg/result; render through cli.Emit", fset.Position(imp.Pos())))
			}
		}
	})

	return violations, err
}

// inSharedPackage reports whether a file is in [sharedPackage]'s own folder. A folder below it is another package, and
// so is one whose path only ends the same.
//
// Parameters:
//   - `root`: the repository's root.
//   - `filename`: the file's path, below the root.
//
// Returns:
//   - `bool`: whether the file is part of the shared package.
func inSharedPackage(root, filename string) bool {
	return filepath.Dir(filename) == filepath.Join(root, filepath.FromSlash(sharedPackage))
}

// walkGoFiles parses every non-test Go file under the directories and calls fn on each. It passes over the folders that
// the go tool does (see [goToolSkips]).
//
// Parameters:
//   - `dirs`: the roots to walk.
//   - `fn`: called with the file name, its parsed form and the file set.
//
// Returns:
//   - `error`: the first read or parse failure.
func walkGoFiles(dirs []string, fn func(filename string, file *ast.File, fset *token.FileSet)) error {

	fset := token.NewFileSet()
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case entry.IsDir() && path != dir && goToolSkips(entry.Name()):
				return filepath.SkipDir
			case entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go"):
				return nil
			}
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			fn(path, file, fset)
			return nil
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// goToolSkips reports whether the go tool passes over a folder of the name: `testdata`, or one that starts with a dot
// or an underscore. No program is built from what is in it.
func goToolSkips(name string) bool {
	return name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// importPath returns the path that an import names, without its quotes.
//
// Parameters:
//   - `imp`: the import.
//
// Returns:
//   - `string`: the path, or "" when it isn't a string, which the parser reports before any walk sees it.
func importPath(imp *ast.ImportSpec) string {

	path, err := strconv.Unquote(imp.Path.Value)
	if err != nil {
		return ""
	}

	return path
}
