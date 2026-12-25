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

// stdoutQuestions are the methods of `os.Stdout` that ask about it and write nothing.
var stdoutQuestions = []string{"Fd", "Name", "Stat"}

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

// NoDirectStdout parses every non-test Go file under the directories and reports each write to stdout that
// bypasses the sink: `fmt.Print*`, the `print` and `println` builtins, any call to `OutOrStdout`, which is the
// command's stdout under another name and is how a hand-shaped write escaped this walk (#794), and every mention of
// `os.Stdout`. A mention is enough, because whatever gets the stream can write to it: `io.WriteString`, an encoder, a
// child process. Only a call that asks about it, one of [stdoutQuestions], is not reported. Two functions are exempt
// and only two: [RunInteractive], the seam every interactive child goes through, and [Emit], which calls `OutOrStdout`
// to build the pipeline every result renders through (10-command-line-interface.md §5, §10).
//
// Parameters:
//   - `dirs`: package directories to walk, recursively; `testdata` directories are skipped.
//
// Returns:
//   - `[]string`: one line per write, as `file:line: what`.
//   - `error`: a file that cannot be read or parsed.
func NoDirectStdout(dirs ...string) ([]string, error) {

	var violations []string
	err := walkGoFiles(dirs, func(filename string, file *ast.File, fset *token.FileSet) {
		exempt := exemptBodies(file)
		ast.Inspect(file, func(node ast.Node) bool {
			if exempt[node] {
				return false
			}
			what, settled := stdoutWrite(node)
			if what != "" {
				violations = append(violations, fmt.Sprintf("%s: %s", fset.Position(node.Pos()), what))
			}
			return !settled
		})
	})

	return violations, err
}

// NoPrivatePipeline parses every non-test Go file of a repository and reports each import of pkg/result outside
// [sharedPackage]: [BuildPipeline] is the one way to a rendering, and a second importer is a second convention
// (10-command-line-interface.md §14). [runtimeResultFiles] are exempt, and say why.
//
// It takes the root and not the directories, so that a package in a new place is read too, and so that an exemption is
// one file: a path that only ends like an exempt one is reported.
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
		if strings.HasPrefix(name, sharedPackage+"/") || slices.Contains(runtimeResultFiles, name) {
			return
		}
		for _, imp := range file.Imports {
			if path, err := strconv.Unquote(imp.Path.Value); err == nil && path == resultImportPath {
				violations = append(violations,
					fmt.Sprintf("%s: imports pkg/result; render through cli.Emit", fset.Position(imp.Pos())))
			}
		}
	})

	return violations, err
}

// exemptBodies returns the function bodies this walk does not look inside.
//
// Two seams, and only these two: [RunInteractive] hands a child process the terminal, and [Emit] is the one
// caller of `OutOrStdout`, because every result reaches stdout through the pipeline it builds
// (10-command-line-interface.md §5, §10). Both live in package `cli`, so a function of either name anywhere
// else is reported like any other.
//
// Parameters:
//   - `file`: the parsed file.
//
// Returns:
//   - `map[ast.Node]bool`: the bodies to skip; empty for every file outside package `cli`.
func exemptBodies(file *ast.File) map[ast.Node]bool {

	exempt := map[ast.Node]bool{}

	if file.Name.Name != "cli" {
		return exempt
	}

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if fn.Name.Name == "RunInteractive" || fn.Name.Name == "Emit" {
			exempt[fn.Body] = true
		}
	}

	return exempt
}

// stdoutWrite classifies one AST node: the write that it is, and whether that settles everything inside it.
//
// Parameters:
//   - `node`: any node.
//
// Returns:
//   - `what`: what was written and how, or "" when it is no write.
//   - `settled`: whether the walk has nothing left to find inside the node.
func stdoutWrite(node ast.Node) (what string, settled bool) {

	switch n := node.(type) {
	case *ast.CallExpr:
		return callWrite(n), false
	case *ast.SelectorExpr:
		switch {
		case isOSStdout(n.X) && slices.Contains(stdoutQuestions, n.Sel.Name):
			return "", true
		case isOSStdout(n.X):
			return "os.Stdout." + n.Sel.Name + " writes to stdout", true
		case isOSStdout(n):
			return "os.Stdout is written to or handed to something else; only RunInteractive may do that", true
		}
	}

	return "", false
}

// callWrite classifies a call that reaches stdout without naming `os.Stdout`: a print builtin, a fmt.Print*, or a call
// to OutOrStdout, which is the command's stdout under another name.
//
// Parameters:
//   - `call`: the call expression.
//
// Returns:
//   - `string`: what was written and how, or "".
func callWrite(call *ast.CallExpr) string {

	switch fun := call.Fun.(type) {
	case *ast.Ident:
		if fun.Name == "print" || fun.Name == "println" {
			return fun.Name + "() writes to stdout"
		}
	case *ast.SelectorExpr:
		switch {
		case isIdent(fun.X, "fmt") && strings.HasPrefix(fun.Sel.Name, "Print"):
			return "fmt." + fun.Sel.Name + " writes to stdout"
		case fun.Sel.Name == "OutOrStdout":
			return "OutOrStdout() is stdout under another name; a result reaches it through cli.Emit"
		}
	}

	return ""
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

// isIdent reports whether the expression is the bare identifier.
func isIdent(expr ast.Expr, name string) bool {
	ident, ok := expr.(*ast.Ident)
	return ok && ident.Name == name
}

// isOSStdout reports whether the expression is the selector `os.Stdout`.
func isOSStdout(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	return ok && isIdent(sel.X, "os") && sel.Sel.Name == "Stdout"
}
