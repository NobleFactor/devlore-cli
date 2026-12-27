// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"

	"github.com/NobleFactor/devlore-cli/pkg/assert"
	"github.com/NobleFactor/devlore-cli/pkg/sink"
	"github.com/NobleFactor/devlore-cli/pkg/status"
	"github.com/NobleFactor/devlore-cli/schema"
)

// RootConfig configures a root CLI command for one of the four programs: devlore-test, lore, star, writ.
type RootConfig struct {
	Name          string // Command name ("lore", "star", "writ", ...)
	Short         string // One-line description
	Long          string // Multi-line description
	DefaultConfig []byte // Schema default config (e.g., schema.LoreDefaultConfig)
	Version       string // Semantic version, set via ldflags
	Commit        string // Git commit hash, set via ldflags
	BuildDate     string // Build timestamp, set via ldflags
	Channel       string // Channel the build follows ("develop", "release"; "" locally), set via ldflags
	Prerelease    bool   // Whether the build takes its channel's pre-releases, set via ldflags

	// What a program installs beyond the binary, its man pages, its completions and its config rides here
	// rather than on a `self` of the program's own: `self` is one command on every program, and a
	// program's additions attach to it (10-command-line-interface.md §2, ruled 2026-09-02). star's
	// extensions are the one user today.
	PostInstallHooks   []func(string) []string // Run after install with the prefix; return installed paths relative to it
	PostUninstallHooks []func(string) error    // Run after uninstall with the prefix
}

// NewRootCmd creates a root cobra command with all shared flags, metadata
// commands, and Viper configuration. The caller adds tool-specific flags
// and subcommands to the returned command.
//
// Parameters:
//   - cfg: root command configuration (name, descriptions, version info)
//
// Returns:
//   - *cobra.Command: configured root command with shared flags and metadata commands
func NewRootCmd(cfg RootConfig) *cobra.Command {

	rootCmd := &cobra.Command{
		Use:               cfg.Name,
		Short:             cfg.Short,
		Long:              cfg.Long,
		DisableAutoGenTag: true,
		// No usage text on an error, ever (10-command-line-interface.md §9, ruled 2026-09-02). Cobra
		// funnels every error through one exit and by default follows each with the usage block; that
		// block is not context-aware, so it is noise after a failed command and noise after a bad flag
		// alike. Set here once; cobra honors the root's setting for every command beneath it.
		SilenceUsage: true,
		CompletionOptions: cobra.CompletionOptions{
			HiddenDefaultCmd: true,
		},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {

			// Construct the package-global status.UI from parsed flags. The same instance flows
			// into RuntimeEnvironmentSpec.Status so --silent applies uniformly to cli.Note,
			// env.Status.Note (provider emissions), and starlark print() output. The choice
			// between Console and Discard is at the construction site — Console always emits;
			// Discard always drops.
			silent := assert.Must(cmd.Flags().GetBool("silent"))
			var s sink.Sink
			if silent {
				s = sink.Discard()
			} else {
				s = sink.Stderr()
			}
			SetUI(status.NewNarrator(cfg.Name, s))

			return initRootConfig(cmd, cfg.Name)
		},
	}

	// `--silent` takes effect immediately, which means before cobra parses anything: a program that narrates
	// while building its command tree -- star, loading its extensions -- would otherwise speak through a
	// narrator that has not been told to be silent. The pre-run below installs the narrator again from the
	// parsed flag, so this is the same decision made twice rather than two decisions (#828).
	if SilentRequested(os.Args[1:]) {
		SetUI(status.NewNarrator(cfg.Name, sink.Discard()))
	} else {
		SetUI(status.NewNarrator(cfg.Name, sink.Stderr()))
	}

	wrapHelp(rootCmd)

	// The common set, on the root: every command of every program accepts every flag, and the shared
	// commands render through the same options as the program's own (§4, §8; ruled 2026-09-03).
	output := &SinkOptions{}
	addOutputFlags(rootCmd, output)
	registerRootOptions(rootCmd, output)

	// Standard flags
	rootCmd.PersistentFlags().String("config", "", "Config file (default: ~/.config/devlore/config.yaml)")
	rootCmd.PersistentFlags().Bool("dry-run", false, "Show what would be done without making changes")
	rootCmd.PersistentFlags().BoolP("verbose", "v", false, "Verbose output")
	AddSilentFlag(rootCmd)

	// Nobody is there to answer: every prompt takes its default (#1005).
	rootCmd.PersistentFlags().Bool("unattended", false, "Force unattended mode (no prompts, sensible defaults)")

	// Model configuration flags
	// Resolution order: CLI flags → Environment → Config file → Keystore (api-key only)
	rootCmd.PersistentFlags().String("model", "", "Model name (e.g., claude-sonnet-4-20250514, gpt-4o)")
	rootCmd.PersistentFlags().String("model-api-key", "", "Model provider API key")
	rootCmd.PersistentFlags().String("model-endpoint", "", "Model provider endpoint URL")
	rootCmd.PersistentFlags().String("model-provider", "", "Model provider: anthropic, openai, azure-openai, ollama, github")

	// Shared metadata commands
	capitalized := strings.ToUpper(cfg.Name[:1]) + cfg.Name[1:]

	manHeader := ManHeader{
		Title:   strings.ToUpper(cfg.Name),
		Section: "1",
		Source:  capitalized + " " + cfg.Version,
		Manual:  capitalized + " Manual",
	}
	configInfo := ConfigInfo{
		Name:          cfg.Name,
		Schema:        schema.DevloreSchema,
		DefaultConfig: cfg.DefaultConfig,
	}

	versionInfo := VersionInfo{
		Version:    cfg.Version,
		Commit:     cfg.Commit,
		BuildDate:  cfg.BuildDate,
		Channel:    cfg.Channel,
		Prerelease: cfg.Prerelease,
	}

	rootCmd.SetHelpCommand(NewHelpCmd(rootCmd, manHeader))
	AddVersionFlag(rootCmd, versionInfo)
	rootCmd.AddCommand(NewVersionCmd(versionInfo))
	rootCmd.AddCommand(NewManCmd(rootCmd, manHeader))
	rootCmd.AddCommand(NewConfigCmd(configInfo))
	rootCmd.AddCommand(NewWorkflowCmd(cfg.Name))
	rootCmd.AddCommand(NewSelfCmd(rootCmd, SelfInstallInfo{
		Name:               cfg.Name,
		Version:            cfg.Version,
		Channel:            cfg.Channel,
		Prerelease:         cfg.Prerelease,
		ManHeader:          manHeader,
		ConfigInfo:         &configInfo,
		PostInstallHooks:   cfg.PostInstallHooks,
		PostUninstallHooks: cfg.PostUninstallHooks,
	}))

	return rootCmd
}

// initRootConfig initializes Viper configuration for a root command.
// Precedence (lowest to highest): config file → environment variables → flags.
//
// Parameters:
//   - cmd: the cobra command triggering initialization
//   - name: tool name ("lore" or "writ"), used as Viper prefix and env prefix
//
// Returns:
//   - error: configuration, config file read, or flag binding failure
func initRootConfig(cmd *cobra.Command, name string) error {
	// A program name may carry a hyphen -- devlore-test -- and a shell variable may not, so the
	// environment prefix is the name upper-cased with `-` as `_`: DEVLORE_TEST_VERBOSE.
	if err := InitViper(ViperConfig{
		Name:            name,
		EnvPrefix:       strings.ReplaceAll(strings.ToUpper(name), "-", "_"),
		UseSharedConfig: true,
	}); err != nil {
		return err
	}

	if cfgFile, _ := cmd.Flags().GetString("config"); cfgFile != "" { //nolint:errcheck // flag registered above
		viper.SetConfigFile(cfgFile)
		if err := viper.ReadInConfig(); err != nil {
			return fmt.Errorf("failed to read config %s: %w", cfgFile, err)
		}
	}

	if err := BindFlags(cmd.Root(), name, true); err != nil {
		return err
	}

	if viper.GetBool(name + ".verbose") {
		Note("Using config: %s", viper.ConfigFileUsed())
	}

	return nil
}

// region Help wrapping

// helpMinimumTextWidth is the narrowest column of text worth hanging under.
//
// Below it, honoring a hanging indent leaves a sliver too narrow to read, so the text goes on the line below its name
// instead, [helpBelowIndent] further in than the name is.
const helpMinimumTextWidth = 24

// helpBelowIndent is how much further in than its name a description starts when it goes on the line below.
const helpBelowIndent = 4

// wrapHelp makes flag usage, a list of commands and a command's `Long` wrap to the terminal, keeping any structure the
// text has.
//
// Cobra's default template calls [pflag.FlagSet.FlagUsages], which is `FlagUsagesWrapped(0)`, and zero means
// no wrapping at all -- so without this every line's width is the author's to maintain by hand, correct only
// on a terminal at least as wide as the constant they guessed (#755). Its help template prints `Long` verbatim
// the same way (#759); [wrapLong] reflows it under one convention: an unindented line is prose and reflows
// with its neighbors, an indented line is structure and keeps its break, and one below `Examples:` stays as written.
//
// pflag's own wrapping is not the answer either. It indents every continuation to the flag's description
// column, having one indent level and no notion of structure, so a two-column usage -- `--output`'s ten
// renderings, each a name and a sentence under its group's heading -- collapses the moment it wraps:
//
//	csv            quoted and parseable; when
//	a spreadsheet or a data tool reads it
//
// [wrapUsageLine] hangs continuations under the text they continue, which is what keeps that readable.
//
// Parameters:
//   - `cmd`: the root command whose usage template is rewritten.
func wrapHelp(cmd *cobra.Command) {

	cobra.AddTemplateFunc("wrappedFlagUsages", func(flags *pflag.FlagSet) string {
		return wrapUsage(flags.FlagUsages(), displayWidth())
	})

	template := cmd.UsageTemplate()
	template = strings.ReplaceAll(template, ".LocalFlags.FlagUsages", "wrappedFlagUsages .LocalFlags")
	template = strings.ReplaceAll(template, ".InheritedFlags.FlagUsages", "wrappedFlagUsages .InheritedFlags")

	cobra.AddTemplateFunc("wrappedCommand", func(listed *cobra.Command) string {
		return wrapCommand(listed, displayWidth())
	})
	template = strings.ReplaceAll(template, "  {{rpad .Name .NamePadding }} {{.Short}}", "{{wrappedCommand .}}")

	cobra.AddTemplateFunc("wrappedLong", func(long string) string {
		return wrapLong(long, displayWidth())
	})
	template = strings.ReplaceAll(template,
		`Use "{{.CommandPath}} [command] --help" for more information about a command.`,
		`{{printf "Use \"%s [command] --help\" for more information about a command." .CommandPath | wrappedLong}}`)
	cmd.SetUsageTemplate(template)

	help := cmd.HelpTemplate()
	help = strings.ReplaceAll(help, "{{. | trimTrailingWhitespaces}}", "{{. | wrappedLong}}")
	cmd.SetHelpTemplate(help)
}

// wrapCommand lays out a command's line in its parent's list: its name, then its description, as [hangDescription] puts
// them together.
//
// The line can't go through [wrapUsageLine], which finds the text by the two spaces before it: the longest name in a
// list has one. No author can keep a description short enough, either, because the names beside it set the room it has.
//
// Parameters:
//   - `cmd`: the command to list.
//   - `width`: the column count to wrap to.
//
// Returns:
//   - `string`: the line, broken across as many lines as it needs.
func wrapCommand(cmd *cobra.Command, width int) string {
	return hangDescription(fmt.Sprintf("  %-*s ", cmd.NamePadding(), cmd.Name()), cmd.Short, width)
}

// hangDescription lays out a name and its description within width.
//
// The description starts beside the name, with every continuation under its start. Where that would leave it fewer than
// [helpMinimumTextWidth] columns, it goes on the line below the name, [helpBelowIndent] further in. Where even that
// leaves it too few, the indent gives way. A name of several words that is wider than the terminal wraps too, unless it's
// a flag's: a reader copies a flag, and a break would change it. So no line is wider than width, unless it's one word or
// one flag with the indent before it.
//
// Parameters:
//   - `name`: the name with the indent before it and the padding after it, or an indent alone.
//   - `description`: the text; runs of whitespace collapse to one space.
//   - `width`: the column count to wrap to.
//
// Returns:
//   - `string`: the lines.
func hangDescription(name, description string, width int) string {

	hang := lipgloss.Width(name)
	if width-hang < helpMinimumTextWidth {
		if bare := strings.TrimSpace(name); bare != "" {
			indent, _, _ := strings.Cut(name, bare)
			hang = len(indent) + helpBelowIndent
			if !flagName.MatchString(bare) {
				bare = strings.Join(wrapProse(bare, width-len(indent)), "\n"+indent)
			}
			name = indent + bare + "\n"
		} else {
			name = ""
		}
		hang = max(0, min(hang, width-helpMinimumTextWidth))
		name += strings.Repeat(" ", hang)
	}

	lines := wrapProse(description, width-hang)
	return strings.TrimRight(name+strings.Join(lines, "\n"+strings.Repeat(" ", hang)), " \n")
}

// flagName matches a text that names one flag and no more, such as `-o, --output string`: each form of the flag, then the
// word for its value.
var flagName = regexp.MustCompile(`^--?\w[^\s,]*(, --?\w[^\s,]*)*( \S+)?$`)

// wrapUsage wraps pflag's laid-out usage block to width, line by line.
//
// The input is pflag's own output with no wrapping applied, so the flag-name column and the description
// column are already aligned; only the over-long lines need breaking.
//
// A usage of more than one line, such as `--output`'s list of renderings, continues in the description column. Where
// the terminal is too narrow for that column, those lines move left as one, under the flag's own description.
//
// Parameters:
//   - `usage`: pflag's rendered usage block.
//   - `width`: the column count to wrap to.
//
// Returns:
//   - `string`: the wrapped block, newline-terminated as pflag's is.
func wrapUsage(usage string, width int) string {

	lines := strings.Split(strings.TrimRight(usage, "\n"), "\n")
	column := usageTextColumn(lines[0])
	below := ""

	wrapped := make([]string, 0, len(lines))
	for _, line := range lines {
		if width-column < helpMinimumTextWidth {
			if leading := len(line) - len(strings.TrimLeft(line, " ")); leading < column {
				below = strings.Repeat(" ", leading+helpBelowIndent)
			} else {
				line = below + line[column:]
			}
		}
		wrapped = append(wrapped, wrapUsageLine(line, width))
	}

	return strings.Join(wrapped, "\n") + "\n"
}

// wrapUsageLine breaks one line at width, hanging continuations under the text they continue.
//
// The hanging indent is where the line's text begins, which is after its leading whitespace and after any
// name column the line carries -- see [usageTextColumn]; [hangDescription] says what a narrow terminal changes. A line that
// names a flag and says nothing about it stays whole. Widths are the columns that a terminal gives a text, not its bytes or
// characters: `é` takes one, and `東` takes two.
//
// Parameters:
//   - `line`: one line of pflag's usage block.
//   - `width`: the column count to wrap to.
//
// Returns:
//   - `string`: the line, broken across as many lines as it needs.
func wrapUsageLine(line string, width int) string {

	if lipgloss.Width(line) <= width || flagName.MatchString(strings.TrimSpace(line)) {
		return line
	}

	column := usageTextColumn(line)
	return hangDescription(line[:column], line[column:], width)
}

// usageTextColumn returns the column at which a usage line's prose begins.
//
// pflag separates a name column from its description with a run of two or more spaces, and `--output`'s
// rendering list uses the same shape one level in. Taking the first such run after the line's first
// non-space character finds the description column on a flag line and the sentence column on a rendering
// line, which is where each one's continuations belong.
//
// Parameters:
//   - `line`: one line of pflag's usage block.
//
// Returns:
//   - `int`: the column, or the line's leading indent when it carries no name column.
func usageTextColumn(line string) int {

	leading := len(line) - len(strings.TrimLeft(line, " "))

	rest := line[leading:]
	for i := 0; i < len(rest)-1; i++ {
		if rest[i] == ' ' && rest[i+1] == ' ' {
			text := i
			for text < len(rest) && rest[text] == ' ' {
				text++
			}
			return leading + text
		}
	}

	return leading
}

// wrapLong reflows a command's `Long` to width under the help convention (#759).
//
// A `Long` is blocks separated by blank lines. Within a block, a line whose first character is not whitespace
// is prose: consecutive prose lines are one paragraph, joined on single spaces and wrapped to width. A line that
// begins with whitespace is structure -- a policy ladder, a table, a list -- and keeps its break and its indent;
// only when it is itself too long does it wrap, as [wrapUsageLine] wraps a usage line. Authored breaks in prose
// are therefore not load-bearing, which is the point: an author who wants a line kept indents it.
//
// What a reader copies goes below a line that says `Examples:` or `Example:`. Every indented line there keeps each of its
// characters, the spaces at its end among them, up to the next line of text without an indent. So does every line that starts
// with a tab, which is how cobra writes the commands in the help of its own `completion`.
//
// Parameters:
//   - `long`: the command's `Long`, as authored.
//   - `width`: the column count to wrap to.
//
// Returns:
//   - `string`: the reflowed text, with no blank line at its end. Every line is right-trimmed, but for those that stay as
//     written.
func wrapLong(long string, width int) string {

	var lines []string
	var paragraph []string
	examples := false
	flush := func() {
		if len(paragraph) > 0 {
			lines = append(lines, wrapProse(strings.Join(paragraph, " "), width)...)
			paragraph = nil
		}
	}

	for _, written := range strings.Split(long, "\n") {
		line := strings.TrimRight(written, " \t")
		switch {
		case strings.HasPrefix(written, "\t"), strings.HasPrefix(written, " ") && examples:
			flush()
			lines = append(lines, written)
		case line == "":
			flush()
			lines = append(lines, "")
		case line[0] == ' ':
			flush()
			lines = append(lines, wrapUsageLine(line, width))
		default:
			examples = line == "Examples:" || line == "Example:"
			paragraph = append(paragraph, line)
		}
	}
	flush()

	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}

	return strings.Join(lines, "\n")
}

// wrapProse word-wraps one paragraph to width, measuring in the columns of a terminal.
//
// Parameters:
//   - `text`: the paragraph; runs of whitespace collapse to one space.
//   - `width`: the column count to wrap to.
//
// Returns:
//   - `[]string`: the paragraph's lines, none over width unless a single word is.
func wrapProse(text string, width int) []string {

	var lines []string
	current := ""

	for _, word := range strings.Fields(text) {
		switch {
		case current == "":
			current = word
		case lipgloss.Width(current)+1+lipgloss.Width(word) > width:
			lines = append(lines, current)
			current = word
		default:
			current += " " + word
		}
	}
	if current != "" {
		lines = append(lines, current)
	}

	return lines
}

// endregion
