// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"go/scanner"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// repositoryRoot is the way from this package's folder to the repository's.
var repositoryRoot = filepath.Join("..", "..", "..")

// outputLinters are the linters that hold the first and the third invariant of 10-command-line-interface.md §14.
var outputLinters = []string{"depguard", "forbidigo", "nolintlint"}

// outputSettings is all of `.golangci.yaml` that bears on those linters.
//
// That is their own settings, and whatever can take a finding of theirs away.
const outputSettings = `
version: "2"
run:
  timeout: 5m
  modules-download-mode: readonly
linters:
  default: none
  enable: [depguard, forbidigo, nolintlint]
  settings:
    depguard:
      rules:
        results:
          files: ["!$test", "!${base-path}/cmd/internal/cli/*.go"]
          deny:
            - pkg: github.com/NobleFactor/devlore-cli/pkg/result$
              desc: return the result to cli.Emit, which renders it
            - pkg: github.com/NobleFactor/devlore-cli/pkg/result/
              desc: return the result to cli.Emit, which renders it
    forbidigo:
      analyze-types: true
      forbid:
        - pattern: ^\w+\.(Stdout|STD_OUTPUT_HANDLE)$
          pkg: ^(os|syscall|golang\.org/x/sys/(unix|windows)|github\.com/NobleFactor/devlore-cli/pkg/sink)$
          msg: a result reaches stdout through cli.Emit, and a child through cli.RunInteractive
        - pattern: ^fmt\.Print(f|ln)?$
          pkg: ^fmt$
          msg: return the result to cli.Emit, or narrate through the sink
    nolintlint:
      allow-unused: true
      require-explanation: true
      require-specific: true
  exclusions:
    generated: strict
    rules:
      - path: (_test\.go$|^cmd/devlore-(docs|index|inventory)/)
        linters: [forbidigo]
`

// outputExceptions is each line that has an exception from the rules on output, below the path of its file.
const outputExceptions = `cmd/internal/cli/interactive.go
  return isTerminal(os.Stdin) && isTerminal(os.Stdout) //nolint:forbidigo // asks about stdout, and writes nothing
  child.Stdout = os.Stdout //nolint:forbidigo // the one place that hands a child the terminal
cmd/internal/cli/width.go
  stdout := int(os.Stdout.Fd()) //nolint:forbidigo // asks how wide it is, and writes nothing
cmd/internal/console/console.go
  output: os.Stdout, //nolint:forbidigo // an interactive session owns the terminal
cmd/writ/writ/migrate_cmd.go
  fi, err := os.Stdout.Stat() //nolint:forbidigo // asks about stdout, and writes nothing
pkg/op/runtime_environment.go
  "github.com/NobleFactor/devlore-cli/pkg/result" //nolint:depguard // the runtime holds a program's pipeline
  out := sink.Stdout() //nolint:forbidigo // the runtime's own result channel, unless a program gives it one
pkg/process/runner.go
  "github.com/NobleFactor/devlore-cli/pkg/result" //nolint:depguard // the runner passes on a program's pipeline
pkg/sink/sink.go
  return &impl{w: os.Stdout, isTTY: detectTTY(os.Stdout)} //nolint:forbidigo // whoever calls this answers for it
`

// linterConfig is the linter's settings, divided only where the settings of one linter have to be told from another's.
type linterConfig struct {
	// what the file says about linters
	Linters struct {
		Enable     []string `yaml:"enable"` // the linters that run
		Exclusions struct {
			Rules []linterExclusion `yaml:"rules"`   // which findings go, and of which linters
			Rest  map[string]any    `yaml:",inline"` // every other setting of the exclusions
		} `yaml:"exclusions"`
		Settings map[string]any `yaml:"settings"` // what each linter is told, by its name
		Rest     map[string]any `yaml:",inline"`  // every other setting of the linters
	} `yaml:"linters"`
	Rest map[string]any `yaml:",inline"` // every other setting
}

// linterExclusion is a rule that takes findings away, from every linter if it names none.
type linterExclusion struct {
	Linters []string       `yaml:"linters"` // the linters that it silences
	Rest    map[string]any `yaml:",inline"` // where it applies, and to what
}

// --- Linter settings ---

// TestLinterSettings_HoldTheOutputRules pins [outputSettings], so a change to one of them changes this file too.
//
// What it leaves out belongs to other linters alone, to a formatter or to the way findings print. The linter would read
// a `.golangci.toml` or a `.golangci.json` in place of `.golangci.yaml`, so no other may be there.
func TestLinterSettings_HoldTheOutputRules(t *testing.T) {

	if files, err := filepath.Glob(filepath.Join(repositoryRoot, ".golangci.*")); err != nil || len(files) != 1 {
		t.Errorf("the linter reads one of %q, want .golangci.yaml alone: %v", files, err)
	}
	source, err := os.ReadFile(filepath.Join(repositoryRoot, ".golangci.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	var got, want linterConfig
	if err := yaml.Unmarshal(source, &got); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte(outputSettings), &want); err != nil {
		t.Fatal(err)
	}

	ours := func(linter string) bool { return slices.Contains(outputLinters, linter) }
	delete(got.Rest, "formatters")
	delete(got.Rest, "output")
	got.Linters.Enable = slices.DeleteFunc(got.Linters.Enable, func(linter string) bool { return !ours(linter) })
	maps.DeleteFunc(got.Linters.Settings, func(linter string, _ any) bool { return !ours(linter) })
	got.Linters.Exclusions.Rules = slices.DeleteFunc(got.Linters.Exclusions.Rules, func(rule linterExclusion) bool {
		return len(rule.Linters) > 0 && !slices.ContainsFunc(rule.Linters, ours)
	})

	if !reflect.DeepEqual(got, want) {
		t.Errorf("the rules on output have the settings\n%s\nwant\n%s", asYAML(t, got), asYAML(t, want))
	}
}

// TestOutputRules_HaveTheseExceptions pins [outputExceptions], so a new or a wider one fails until the list has it.
//
// Golangci-lint takes a `//nolint` at the end of a line for that line. One on a line of its own is for all of the
// statement, the function or the file below it, and the list has none of those.
func TestOutputRules_HaveTheseExceptions(t *testing.T) {

	// Golangci-lint 2.16 itself reads each of these so.
	for comment, want := range map[string]bool{
		"//nolint:forbidigo // why":            true,
		"//nolint:gosec, Depguard // why":      true,
		"// / nolint:x/y,forbidigo // why":     true,
		"//nolint:gosec,all // why":            true,
		"//nolint:allowed // starts with all":  true,
		"//nolint // why":                      true,
		"//nolint:gosec // not forbidigo":      false,
		"//nolint:gosec,allowed // comes late": false,
		"//nolint,forbidigo // no colon":       false,
		"// see //nolint:forbidigo":            false,
		"/* nolint:forbidigo */":               false,
	} {
		if got := isException(comment); got != want {
			t.Errorf("%s: %t, want %t", comment, got, want)
		}
	}

	var got strings.Builder
	files := goFiles(t)
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if lines := exceptionsIn(files[file]); len(lines) > 0 {
			got.WriteString(file + "\n  " + strings.Join(lines, "\n  ") + "\n")
		}
	}
	if got.String() != outputExceptions {
		t.Errorf("the exceptions are\n%s\nwant\n%s", got.String(), outputExceptions)
	}
}

// TestGoFiles_AreWhereTheLinterLooks pins that golangci-lint reads every Go file but the tests and two more.
//
// It reads what `go list ./...` names, and the gate runs it for each of the three systems. That leaves out folders such
// as `testdata`, `vendor` and those whose names start with a dot or an underscore, though Go can build what is in them.
// It also leaves out a module below this one, a folder that `go.mod` ignores, and a file for another system. The two
// are an example that a test reads, and the code for systems other than the three.
func TestGoFiles_AreWhereTheLinterLooks(t *testing.T) {

	reads := map[string]bool{}
	for _, system := range []string{"linux", "darwin", "windows"} {
		list := exec.CommandContext(t.Context(), "go", "list", "-find",
			"-f", `{{range .GoFiles}}{{$.ImportPath}}/{{.}}{{"\n"}}{{end}}`, "./...")
		list.Dir = repositoryRoot
		list.Env = append(os.Environ(), "GOOS="+system)
		list.Stderr = os.Stderr
		files, err := list.Output()
		if err != nil {
			t.Fatalf("go list for %s: %v", system, err)
		}
		for _, file := range strings.Fields(string(files)) {
			reads[strings.TrimPrefix(file, "github.com/NobleFactor/devlore-cli/")] = true
		}
	}

	var got []string
	for _, file := range slices.Sorted(maps.Keys(goFiles(t))) {
		if !reads[file] {
			got = append(got, file)
		}
	}
	want := []string{"pkg/op/claimcheck/testdata/violator/violator.go", "pkg/platform/detect_other.go"}
	if !slices.Equal(got, want) {
		t.Errorf("golangci-lint passes over %q, want %q alone", got, want)
	}
}

// --- OutOrStdout ---

// TestOutOrStdout_HasOneUser pins that one line alone names the method that gives a command stdout: the call in [Emit].
//
// A call spells that name, on a command, on an interface or on a type that embeds a command, and so does a look-up by a
// name in the code. So this counts the name, in every Go file but the tests, whatever system the file is for. No field
// or function can have that name either. A name that the code doesn't write out whole gets past this.
func TestOutOrStdout_HasOneUser(t *testing.T) {

	for source, want := range map[string]int{
		"var w = cmd.OutOrStdout()":                                           1,
		"var write = (*cobra.Command).OutOrStdout":                            1,
		"func send(c interface{ OutOrStdout() io.Writer }) {}":                1,
		"func both(a, b *cobra.Command) { a.OutOrStdout(); b.OutOrStdout() }": 2,
		`var m = reflect.ValueOf(c).MethodByName("OutOrStdout")`:              1,
		"var w = cmd.OutOrStderr() // where OutOrStdout would be wrong":       0,
		"/* OutOrStdout is Emit's. */ var file = streams.Stdout":              0,
		`var help = "the rendering goes to stdout, narration to stderr"`:      0,
		"type withoutOutOrStdoutChange struct{}":                              0,
		`const label = "OutOrStdoutish"`:                                      0,
	} {
		if got := usesOfOutOrStdout([]byte("package probe\n" + source)); got != want {
			t.Errorf("%s: %d, want %d", source, got, want)
		}
	}

	got := map[string]int{}
	for file, source := range goFiles(t) {
		if uses := usesOfOutOrStdout(source); uses > 0 {
			got[file] = uses
		}
	}
	if want := map[string]int{"cmd/internal/cli/output.go": 1}; !maps.Equal(got, want) {
		t.Errorf("a result reaches stdout through cli.Emit alone, and OutOrStdout stands in %v, want %v", got, want)
	}
}

// region HELPER FUNCTIONS

// goFiles reads every Go file of the repository but the tests.
//
// It passes over `.git`, and over a folder that is a checkout of its own, such as a worktree below this one.
//
// Parameters:
//   - `t`: the test harness.
//
// Returns:
//   - `map[string][]byte`: the source of each file, by its path from the repository's root, with slashes.
func goFiles(t *testing.T) map[string][]byte {

	t.Helper()

	files := map[string][]byte{}
	repository := os.DirFS(repositoryRoot)
	err := fs.WalkDir(repository, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			_, err := fs.Stat(repository, path.Join(name, ".git"))
			if path.Base(name) == ".git" || name != "." && err == nil {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			files[name], err = fs.ReadFile(repository, name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

// exceptionsIn finds the exceptions from [outputLinters] in the source of a Go file.
//
// Parameters:
//   - `source`: the file.
//
// Returns:
//   - `[]string`: the line that has each, with one space wherever it has more.
func exceptionsIn(source []byte) []string {

	var found []string
	lines := strings.Split(string(source), "\n")
	scan(source, func(line int, kind token.Token, text string) {
		if kind == token.COMMENT && isException(text) {
			found = append(found, strings.Join(strings.Fields(lines[line-1]), " "))
		}
	})

	return found
}

// isException reports whether golangci-lint takes a comment for an exception from one of [outputLinters].
//
// That is a `//nolint` that names it, one that names no linter, or one whose names start with `all`.
//
// Parameters:
//   - `comment`: the comment, with the slashes that start it.
//
// Returns:
//   - `bool`: whether it's one.
func isException(comment string) bool {

	directive := strings.TrimLeft(comment, "/ ")
	names, named := strings.CutPrefix(directive, "nolint:")
	if !named {
		return directive == "nolint" || strings.HasPrefix(directive, "nolint ")
	}

	names, _, _ = strings.Cut(names, "//")
	return strings.HasPrefix(names, "all") || slices.ContainsFunc(strings.Split(names, ","), func(name string) bool {
		name = strings.ToLower(strings.TrimSpace(name))
		return name == "all" || slices.Contains(outputLinters, name)
	})
}

// outOrStdout matches the method's name where it stands as a word of its own.
var outOrStdout = regexp.MustCompile(`\bOutOrStdout\b`)

// usesOfOutOrStdout counts how often the code of a Go file has the word `OutOrStdout`: as a name, or in a string.
//
// Parameters:
//   - `source`: the file.
//
// Returns:
//   - `int`: how often.
func usesOfOutOrStdout(source []byte) int {

	uses := 0
	scan(source, func(_ int, kind token.Token, text string) {
		if kind == token.IDENT || kind == token.STRING {
			uses += len(outOrStdout.FindAllString(text, -1))
		}
	})

	return uses
}

// scan reads the words of a Go file, comments among them.
//
// Parameters:
//   - `source`: the file.
//   - `visit`: gets the line, the kind and the text of each.
func scan(source []byte, visit func(line int, kind token.Token, text string)) {

	files := token.NewFileSet()
	file := files.AddFile("", files.Base(), len(source))
	var words scanner.Scanner
	words.Init(file, source, nil, scanner.ScanComments)

	for {
		position, kind, text := words.Scan()
		if kind == token.EOF {
			return
		}
		visit(file.Line(position), kind, text)
	}
}

// asYAML writes settings the way that their file does.
//
// Parameters:
//   - `t`: the test harness.
//   - `config`: the settings.
//
// Returns:
//   - `string`: the text.
func asYAML(t *testing.T, config linterConfig) string {

	t.Helper()
	text, err := yaml.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

// endregion
