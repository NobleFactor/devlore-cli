// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
)

// region Tests

// TestWrapUsage_HangsUnderTheTextItContinues is why this wrapper exists rather than pflag's.
//
// pflag indents every continuation to the flag's description column, having one indent level and no notion
// of structure. A two-column usage -- `--output`'s renderings, each a name and a sentence -- collapses the
// moment it wraps, and the column is exactly what made the list scannable.
func TestWrapUsage_HangsUnderTheTextItContinues(t *testing.T) {

	const line = "      csv            quoted and parseable; when a spreadsheet or a data tool reads it"

	got := strings.Split(strings.TrimRight(wrapUsage(line, 50), "\n"), "\n")

	if len(got) < 2 {
		t.Fatalf("did not wrap at 50:\n%s", strings.Join(got, "\n"))
	}
	for i, l := range got {
		if len([]rune(l)) > 50 {
			t.Errorf("line %d is %d columns, want <= 50: %q", i, len([]rune(l)), l)
		}
	}

	// "      csv            " is 21 columns: six of indent, three of name, twelve of padding.
	for i, l := range got[1:] {
		if !strings.HasPrefix(l, strings.Repeat(" ", 21)) {
			t.Errorf("continuation %d does not hang under the sentence: %q", i, l)
		}
		if strings.HasPrefix(l, strings.Repeat(" ", 22)) {
			t.Errorf("continuation %d is over-indented: %q", i, l)
		}
	}
}

// TestWrapUsage_ProseHangsAtItsIndent covers a line with no name column.
func TestWrapUsage_ProseHangsAtItsIndent(t *testing.T) {

	const line = "      Output rendering. json is the default and the native format, and the rest present it."

	got := strings.Split(strings.TrimRight(wrapUsage(line, 40), "\n"), "\n")

	if len(got) < 2 {
		t.Fatalf("did not wrap at 40:\n%s", strings.Join(got, "\n"))
	}
	for i, l := range got[1:] {
		if !strings.HasPrefix(l, "      ") || strings.HasPrefix(l, "       ") {
			t.Errorf("continuation %d does not hang at the leading indent: %q", i, l)
		}
	}
}

// TestWrapUsage_LeavesShortLinesAlone pins that wrapping is not reformatting.
func TestWrapUsage_LeavesShortLinesAlone(t *testing.T) {

	const line = "  -o, --output string   Output rendering."

	if got := wrapUsage(line, 100); got != line+"\n" {
		t.Errorf("a line inside the width was altered:\n%q", got)
	}
}

// TestWrapping_AtItsLimits pins every rule of the layout at the last width where it holds, and one column further, to the
// character. A description needs 24 columns beside its name. With fewer it goes on the line below, four columns further in,
// or less where that would leave it fewer than 24 again.
func TestWrapping_AtItsLimits(t *testing.T) {

	const flag = "  --flag string  one two three four five six"
	const more = "                 seven eight nine ten eleven"

	for _, limit := range []struct {
		name  string
		wrap  func(text string, width int) string
		text  string
		width int
		want  string
	}{
		{"a line that fits stays as it is", wrapUsageLine, "  é é é", 7, "  é é é"},
		{"and wraps when it doesn't", wrapUsageLine, "  é é é", 6, "é é é"},
		{"24 columns are enough", wrapUsageLine, flag, 41, "  --flag string  one two three four five\n                 six"},
		{"23 are not", wrapUsageLine, flag, 40, "  --flag string\n      one two three four five six"},
		{"below, 24 are enough", wrapUsageLine, flag, 30, "  --flag string\n      one two three four five\n      six"},
		{"below, 23 are not", wrapUsageLine, flag, 29, "  --flag string\n     one two three four five\n     six"},
		{
			"a second line keeps its column", wrapUsage, flag + "\n" + more, 41,
			"  --flag string  one two three four five\n                 six\n                 seven eight nine ten\n                 eleven\n",
		},
		{
			"or moves with the first", wrapUsage, flag + "\n" + more, 40,
			"  --flag string\n      one two three four five six\n      seven eight nine ten eleven\n",
		},
		{"a first column wraps within its indent", wrapLong, "  the channel of x  text", 16, "  the channel of\n  x\ntext"},
		{"the next word counts in columns", wrapLong, "東京 東京 東京", 14, "東京 東京 東京"},
		{"and not in characters", wrapLong, "東京 東京 東京", 13, "東京 東京\n東京"},
		{"a heading may have spaces after it", wrapLong, "Examples:  \n  probe version", 8, "Examples:\n  probe version"},
	} {
		if got := limit.wrap(limit.text, limit.width); got != limit.want {
			t.Errorf("%s: at %d columns, got\n%s\nwant\n%s", limit.name, limit.width, got, limit.want)
		}
	}

	if got, want := wrapCommand(&cobra.Command{Use: "probe"}, 80), "  probe"; got != want {
		t.Errorf("a command without a description gives %q, want %q", got, want)
	}
}

// TestWrapCommand_HangsUnderTheDescription runs a program's help, so that it also fails when cobra changes the template
// that [wrapHelp] rewrites. The longest name in a list has one space before its description, and the others have more.
func TestWrapCommand_HangsUnderTheDescription(t *testing.T) {

	t.Setenv("COLUMNS", "60")

	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
	for _, name := range []string{"reconcile", "decommission-everything"} {
		root.AddCommand(&cobra.Command{
			Use:   name,
			Short: "Report deployed state: what should be present, from where, and what's missing or different",
			Run:   func(*cobra.Command, []string) {},
		})
	}

	var out bytes.Buffer
	root.SetOut(&out)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	_, list, found := strings.Cut(out.String(), "Available Commands:\n")
	if !found {
		t.Fatalf("the help lists no commands:\n%s", out.String())
	}
	list, _, _ = strings.Cut(list, "\n\n")

	hang := strings.Repeat(" ", len("  decommission-everything "))
	wrapped := 0
	for _, line := range strings.Split(list, "\n") {
		if len([]rune(line)) > 60 {
			t.Errorf("a line is %d columns, want <= 60: %q", len([]rune(line)), line)
		}
		if strings.HasPrefix(line, "   ") {
			wrapped++
			if !strings.HasPrefix(line, hang) || strings.HasPrefix(line, hang+" ") {
				t.Errorf("a continuation doesn't hang under the description: %q", line)
			}
		}
	}
	if wrapped < 2 {
		t.Errorf("%d lines continue a description, want one or more for each command:\n%s", wrapped, list)
	}
}

// TestHelp_FitsANarrowTerminal runs a program's help where a name leaves its description too little room: a list of
// commands with a long extension name in it, and the flags, `--output`'s renderings among them. No line may be wider
// than the terminal unless it is one word, and every word of the help is there, in its order, at any width.
func TestHelp_FitsANarrowTerminal(t *testing.T) {

	help := func(width int) string {
		t.Setenv("COLUMNS", strconv.Itoa(width))
		root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
		for _, name := range []string{"reconcile", "com.example.operations.release-notes"} {
			root.AddCommand(&cobra.Command{
				Use:   name,
				Short: "Report deployed state: what should be present, from where, and what's missing or different",
				Run:   func(*cobra.Command, []string) {},
			})
		}
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetArgs([]string{"--help"})
		if err := root.Execute(); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	words := strings.Fields(help(1000))
	for _, width := range []int{32, 40, 60, 80} {
		got := help(width)
		for _, line := range strings.Split(got, "\n") {
			if len([]rune(line)) > width && len(strings.Fields(line)) > 1 {
				t.Errorf("at %d columns a line has %d: %q", width, len([]rune(line)), line)
			}
		}
		if !slices.Equal(strings.Fields(got), words) {
			t.Errorf("at %d columns the help says something else:\n%s", width, got)
		}
	}

	// The description goes below its name and further in, so a reader can tell the two apart.
	want := "  reconcile\n      Report deployed state:"
	if got := help(32); !strings.Contains(got, want) {
		t.Errorf("at 32 columns the list has no %q:\n%s", want, got)
	}
	// A list inside a usage keeps its levels: a group, a rendering in it, and what that's for.
	want = "      Nothing\n        none\n          nothing at all; when you want\n"
	if got := help(40); !strings.Contains(got, want) {
		t.Errorf("at 40 columns the renderings have no %q:\n%s", want, got)
	}
}

// TestWrapLong_ProseReflowsToTheWidth is #759's premise: a paragraph an author wrapped at 80 reflows to the
// terminal, at 60 and at 100 alike, with no line over the width.
func TestWrapLong_ProseReflowsToTheWidth(t *testing.T) {

	const long = "Report deployed state: what should be present, where it should have come from, and\n" +
		"what's missing or different.\n" +
		"\n" +
		"The report is derived from the store (the run index plus the persisted graphs and\n" +
		"traces) -- never from a directory scan -- and has four sections: the registered layer\n" +
		"tree, the deployed inventory classified against the live filesystem, the package\n" +
		"operations writ's runs performed, and store health."

	for _, width := range []int{60, 100} {
		got := strings.Split(wrapLong(long, width), "\n")
		for i, l := range got {
			if len([]rune(l)) > width {
				t.Errorf("width %d: line %d is %d columns: %q", width, i, len([]rune(l)), l)
			}
		}
		blank := 0
		for _, l := range got {
			if l == "" {
				blank++
			}
		}
		if blank != 1 {
			t.Errorf("width %d: %d blank lines, want the one that separates the paragraphs:\n%s", width, blank, strings.Join(got, "\n"))
		}
	}
	// The author broke the first line at 82 columns; at 100 the paragraph packs past it.
	if first := strings.SplitN(wrapLong(long, 100), "\n", 2)[0]; len([]rune(first)) <= 82 {
		t.Errorf("at 100 the first paragraph did not reflow past the authored break: %q", first)
	}
}

// TestWrapLong_StructureKeepsItsBreaks is why #755 left `Long` alone: a policy ladder is one entry per line, and
// stays so at any width, indent intact.
func TestWrapLong_StructureKeepsItsBreaks(t *testing.T) {

	const long = "What each outcome does to the exit status is the signing policy ladder:\n" +
		"\n" +
		"  ignore           No verification at all\n" +
		"  report           (default) Report every outcome; never fail\n" +
		"  reject           Reject anything that is not valid"

	got := strings.Split(wrapLong(long, 100), "\n")
	want := strings.Split(long, "\n")
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d changed:\n got %q\nwant %q", i, got[i], want[i])
		}
	}
}

// TestWrapLong_AnOverLongStructureLineHangsUnderItsColumn: a table row too wide for the terminal wraps as a
// usage line does, its continuation under the sentence, not under the name.
func TestWrapLong_AnOverLongStructureLineHangsUnderItsColumn(t *testing.T) {

	const long = "  modified-or-stale  Differs, but the run predates recorded content identity: attribution indeterminate"

	got := strings.Split(wrapLong(long, 60), "\n")
	if len(got) < 2 {
		t.Fatalf("did not wrap at 60: %q", got)
	}
	for i, l := range got {
		if len([]rune(l)) > 60 {
			t.Errorf("line %d is %d columns: %q", i, len([]rune(l)), l)
		}
	}
	if !strings.HasPrefix(got[1], strings.Repeat(" ", 21)) || strings.HasPrefix(got[1], strings.Repeat(" ", 22)) {
		t.Errorf("continuation does not hang under the sentence column (21): %q", got[1])
	}
}

// TestWrapLong_AFirstColumnWrapsUnlessItNamesAFlag: a phrase in a row's first column wraps at its spaces like any prose.
// A reader copies the name of a flag, so that stays whole on a terminal of any width.
func TestWrapLong_AFirstColumnWrapsUnlessItNamesAFlag(t *testing.T) {

	const phrase = "  the channel of this build  the one that it was made on"
	const item = "  - an item of a list  what it stands for"
	for _, row := range []string{phrase, item} {
		got := wrapLong(row, 16)
		for _, line := range strings.Split(got, "\n") {
			if lipgloss.Width(line) > 16 {
				t.Errorf("a line has %d columns, want <= 16: %q", lipgloss.Width(line), line)
			}
		}
		if !slices.Equal(strings.Fields(got), strings.Fields(row)) {
			t.Errorf("the row says something else:\n%s", got)
		}
	}
	if got, want := wrapLong(phrase, 16), "  the channel of\n  this build\n"; !strings.HasPrefix(got, want) {
		t.Errorf("got\n%s\nwant it to start with\n%s", got, want)
	}

	for _, flag := range []string{"--channel <channel>", "-o, --output string", "-h, --help[=true|false]"} {
		if got, want := wrapLong("  "+flag+"  what it is for", 12), "  "+flag+"\n"; !strings.HasPrefix(got, want) {
			t.Errorf("got\n%s\nwant it to start with\n%s", got, want)
		}
		if got, want := wrapLong("  "+flag, 12), "  "+flag; got != want {
			t.Errorf("alone in its row, a flag gives\n%s\nwant\n%s", got, want)
		}
	}
	const sentence = "  --yes or --force, whichever you like  both do it"
	if got, want := wrapLong(sentence, 16), "  --yes or\n  --force,\n  whichever you\n  like\n"; !strings.HasPrefix(got, want) {
		t.Errorf("got\n%s\nwant it to start with\n%s", got, want)
	}
}

// TestWrapLong_AnExampleStaysAsWritten: a reader copies what is below `Examples:`, so every line there keeps each of its
// characters at any width, whatever a shell makes of them: the text in quotes here has spaces and a tab at the end of its
// lines, and a line of spaces alone. The next line without an indent ends the block, and the rows before and after it
// wrap like any other.
func TestWrapLong_AnExampleStaysAsWritten(t *testing.T) {

	const examples = "  probe completion bash > /etc/bash_completion.d/probe\n" +
		"  PROBE_VERSION=<release tag> probe self upgrade --yes    # that release, whatever the channel\n" +
		"  WORK=$(printf '%s' 'a) b') probe completion bash > /dev/null\n" +
		"\n" +
		"  probe self install /usr/local --shell bash \\\n" +
		"      --channel stable --force\n" +
		"\tprobe version    # on a line that starts with a tab\n" +
		"  printf '%s' 'two spaces end this line  \n" +
		"   \n" +
		"    and a tab ends this one, which is long enough to break\t\n" +
		"  '"
	const row = "  probe count <10    Values >10 are outside the accepted range"

	for _, heading := range []string{"Examples:", "Example:"} {
		got := wrapLong(row+"\n\n"+heading+"\n"+examples+"\n\nRows:\n"+row, 32)
		block := heading + "\n" + examples + "\n\nRows:\n"
		if !strings.Contains(got, block) {
			t.Fatalf("the help has no block %q:\n%s", block, got)
		}
		rest := strings.Replace(got, block, "", 1)
		if want := strings.Fields(row + row); !slices.Equal(strings.Fields(rest), want) {
			t.Errorf("the rows say %q, want %q", strings.Fields(rest), want)
		}
		for _, line := range strings.Split(rest, "\n") {
			if len([]rune(line)) > 32 {
				t.Errorf("a row has %d columns, want <= 32: %q", len([]rune(line)), line)
			}
		}
	}

	const cobras = "\tprobe completion bash > $(brew --prefix)/etc/bash_completion.d/probe"
	if got := wrapLong(cobras, 32); got != cobras {
		t.Errorf("a line that starts with a tab broke:\n got %q\nwant %q", got, cobras)
	}
}

// TestWrapLong_MeasuresColumns: a line takes the columns that a terminal gives it, not its bytes or its characters. `é`
// has two bytes and takes one column, and `東` is one character and takes two. A row's first column counts the same way.
func TestWrapLong_MeasuresColumns(t *testing.T) {

	for _, text := range []struct {
		long  string
		width int
		want  string
	}{
		{"é é é é é é", 5, "é é é\né é é"},
		{"東京 東京 東京 東京 完了", 14, "東京 東京 東京\n東京 完了"},
		{"  東京  one two three four five six seven", 32, "  東京  one two three four five\n        six seven"},
		{"  東京東京  one two", 18, "  東京東京\none two"},
		{"  東京 東京 東京  one", 12, "  東京 東京\n  東京\none"},
	} {
		if got := wrapLong(text.long, text.width); got != text.want {
			t.Errorf("at %d columns: got\n%s\nwant\n%s", text.width, got, text.want)
		}
	}
}

// TestHelp_KeepsTheLastExample runs a program's help whose description ends with an example, because the template that
// prints it has a trim of its own. The blank lines after the example go.
func TestHelp_KeepsTheLastExample(t *testing.T) {

	const example = "Example:\n  printf '%s' 'two spaces end this line  \n  and this one'  "

	t.Setenv("COLUMNS", "80")
	var out bytes.Buffer
	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe", Long: "A probe.\n\n" + example + "\n\n\t\n"})
	root.SetOut(&out)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if want := "A probe.\n\n" + example + "\n\nUsage:\n"; !strings.HasPrefix(out.String(), want) {
		t.Errorf("the help starts with\n%q\nwant\n%q", out.String()[:min(len(out.String()), len(want))], want)
	}
}

// TestHelp_KeepsAUsageAndItsAliases: a reader copies these too, so they stay whole on a terminal of any width.
func TestHelp_KeepsAUsageAndItsAliases(t *testing.T) {

	t.Setenv("COLUMNS", "16")
	var out bytes.Buffer
	root := NewRootCmd(RootConfig{Name: "probe", Short: "a probe"})
	root.AddCommand(&cobra.Command{
		Use:     "decommission <deployment> [<scope>...]",
		Aliases: []string{"undeploy", "take-down"},
		Short:   "Remove a deployment",
		Run:     func(*cobra.Command, []string) {},
	})
	root.SetOut(&out)
	root.SetArgs([]string{"decommission", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	const want = "Usage:\n  probe decommission <deployment> [<scope>...] [flags]\n\nAliases:\n  decommission, undeploy, take-down\n"
	if !strings.Contains(out.String(), want) {
		t.Errorf("the help has no\n%s\n%s", want, out.String())
	}
}

// TestWrapLong_TrailingWhitespaceGoes: outside an example, every line is right-trimmed.
func TestWrapLong_TrailingWhitespaceGoes(t *testing.T) {

	for _, l := range strings.Split(wrapLong("prose with a trailing space \n  structure too \n", 80), "\n") {
		if strings.TrimRight(l, " ") != l {
			t.Errorf("trailing whitespace survived: %q", l)
		}
	}
}

// endregion
