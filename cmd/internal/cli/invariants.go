// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"fmt"
	"slices"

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
