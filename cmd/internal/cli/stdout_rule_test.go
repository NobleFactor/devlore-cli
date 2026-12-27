// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package cli

import (
	"bytes"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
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

// linterConfig is all of `.golangci.yaml` that can touch those rules. A setting that has no field here fails the tests, so
// nobody loosens a rule by one that they don't judge.
type linterConfig struct {
	Linters struct {
		Default    string   `yaml:"default"`
		Enable     []string `yaml:"enable"`
		Exclusions struct {
			Generated string `yaml:"generated"`
			Rules     []struct {
				Linters []string `yaml:"linters"`
				Path    string   `yaml:"path"`
				Text    string   `yaml:"text"`
			} `yaml:"rules"`
		} `yaml:"exclusions"`
		Settings struct {
			Depguard struct {
				Rules map[string]struct {
					Deny []struct {
						Desc string `yaml:"desc"`
						Pkg  string `yaml:"pkg"`
					} `yaml:"deny"`
					Files []string `yaml:"files"`
				} `yaml:"rules"`
			} `yaml:"depguard"`
			Forbidigo struct {
				AnalyzeTypes bool `yaml:"analyze-types"`
				Forbid       []struct {
					Msg     string `yaml:"msg"`
					Pattern string `yaml:"pattern"`
					Pkg     string `yaml:"pkg"`
				} `yaml:"forbid"`
			} `yaml:"forbidigo"`
			Nolintlint struct {
				RequireExplanation bool `yaml:"require-explanation"`
				RequireSpecific    bool `yaml:"require-specific"`
			} `yaml:"nolintlint"`

			OfOtherLinters map[string]any `yaml:",inline"`
		} `yaml:"settings"`
	} `yaml:"linters"`
	Run struct {
		ModulesDownloadMode string `yaml:"modules-download-mode"`
		Timeout             string `yaml:"timeout"`
	} `yaml:"run"`

	Formatters any    `yaml:"formatters"`
	Output     any    `yaml:"output"`
	Version    string `yaml:"version"`
}

// TestLinterRules_NameStdoutAndTheRenderer holds the settings of golangci-lint to the first and the third invariant of
// 10-command-line-interface.md §14: which names its rules refuse, and which they leave alone.
//
// It doesn't run the linter. `make lint-all` does, and shows there that a rule refuses each line that has an exception from
// it, because nolintlint reports an exception that its rule doesn't need.
func TestLinterRules_NameStdoutAndTheRenderer(t *testing.T) {

	config := readLinterConfig(t)
	for _, linter := range outputLinters {
		if !slices.Contains(config.Linters.Enable, linter) {
			t.Errorf("%s isn't enabled, and 10-command-line-interface.md §14 needs it", linter)
		}
	}
	settings := config.Linters.Settings
	if !settings.Forbidigo.AnalyzeTypes {
		t.Error("forbidigo has to look up what a name stands for, or another name for the import gets past it")
	}
	if exceptions := settings.Nolintlint; !exceptions.RequireExplanation || !exceptions.RequireSpecific {
		t.Errorf("nolintlint has to demand a reason and a linter's name: %+v", exceptions)
	}

	const module = "github.com/NobleFactor/devlore-cli/"
	for _, use := range []struct {
		name, importPath string
		refused          bool
	}{
		{"os.Stdout", "os", true},
		{"sink.Stdout", module + "pkg/sink", true},
		{"syscall.Stdout", "syscall", true},
		{"syscall.STD_OUTPUT_HANDLE", "syscall", true},
		{"unix.Stdout", "golang.org/x/sys/unix", true},
		{"windows.Stdout", "golang.org/x/sys/windows", true},
		{"windows.STD_OUTPUT_HANDLE", "golang.org/x/sys/windows", true},
		{"fmt.Print", "fmt", true},
		{"fmt.Printf", "fmt", true},
		{"fmt.Println", "fmt", true},

		{"os.Stderr", "os", false},
		{"os.Stdout", "example.com/os", false},
		{"sink.Stderr", module + "pkg/sink", false},
		{"exec.Cmd.Stdout", "os/exec", false},
		{"fmt.Fprintln", "fmt", false},
		{"fmt.Println", "example.com/fmt", false},
		{"println", module + "pkg/text", false},
	} {
		refused := false
		for _, rule := range settings.Forbidigo.Forbid {
			refused = refused ||
				regexp.MustCompile(rule.Pattern).MatchString(use.name) && regexp.MustCompile(rule.Pkg).MatchString(use.importPath)
		}
		if refused != use.refused {
			t.Errorf("forbidigo refuses %s of %s: %t, want %t", use.name, use.importPath, refused, use.refused)
		}
	}

	for name, rule := range settings.Depguard.Rules {
		if want := []string{"!$test", "!${base-path}/cmd/internal/cli/*.go"}; !slices.Equal(rule.Files, want) {
			t.Errorf("depguard's rule %s is for the files %q, want %q", name, rule.Files, want)
		}
	}
	for importPath, want := range map[string]bool{
		module + "pkg/result":     true,
		module + "pkg/result/xml": true,
		module + "pkg/resultset":  false,
	} {
		refused := false
		for _, rule := range settings.Depguard.Rules {
			for _, denied := range rule.Deny {
				if exact, found := strings.CutSuffix(denied.Pkg, "$"); found {
					refused = refused || importPath == exact
				} else {
					refused = refused || strings.HasPrefix(importPath, denied.Pkg)
				}
			}
		}
		if refused != want {
			t.Errorf("depguard refuses the import of %s: %t, want %t", importPath, refused, want)
		}
	}
}

// TestLinterExclusions_SpareTestsAndTools pins that no exclusion hides anything else from the rules that
// [TestLinterRules_NameStdoutAndTheRenderer] holds. An exclusion's path is an expression, so a short one hides more than it
// seems to: `.git` hid every path with `git` in it.
func TestLinterExclusions_SpareTestsAndTools(t *testing.T) {

	exclusions := readLinterConfig(t).Linters.Exclusions
	if exclusions.Generated != "strict" {
		t.Errorf("exclusions.generated is %q, want strict, which goes by Go's own mark for generated code", exclusions.Generated)
	}

	tools := regexp.MustCompile(`^cmd/devlore-(docs|index|inventory)/`)
	for _, rule := range exclusions.Rules {
		ours := slices.ContainsFunc(rule.Linters, func(name string) bool { return slices.Contains(outputLinters, name) })
		switch {
		case len(rule.Linters) > 0 && !ours:

		case rule.Text != "" && slices.Equal(rule.Linters, []string{"nolintlint"}):
			for _, finding := range []string{
				`directive ` + "`//nolint:depguard // why`" + ` is unused for linter "depguard"`,
				`directive ` + "`//nolint:forbidigo // why`" + ` is unused for linter "forbidigo"`,
				`directive ` + "`//nolint:forbidigo`" + ` should provide explanation such as ` + "`//nolint:forbidigo // this is why`",
				`directive ` + "`//nolint // why`" + ` should mention specific linter such as ` + "`//nolint:my-linter`",
			} {
				if regexp.MustCompile(rule.Text).MatchString(finding) {
					t.Errorf("the exclusion %q hides this finding: %s", rule.Text, finding)
				}
			}

		case rule.Text != "" || rule.Path == "":
			t.Errorf("an exclusion from %q goes by path alone, and this one doesn't: %+v", outputLinters, rule)

		default:
			for _, file := range goFiles(t) {
				if regexp.MustCompile(rule.Path).MatchString(file) && !tools.MatchString(file) {
					t.Errorf("the exclusion %q spares %s", rule.Path, file)
				}
			}
		}
	}
}

// TestOutOrStdout_HasOneUser pins that no other Go file than [Emit]'s names the method that gives a command stdout.
//
// A call spells that name, on a command, on an interface or on a type that embeds a command, and so does a look-up by name.
// So this looks for the name alone, in every Go file but the tests, whatever system the file is for. No field or function
// can have that name either.
func TestOutOrStdout_HasOneUser(t *testing.T) {

	for source, want := range map[string]bool{
		"var w = cmd.OutOrStdout()":                                      true,
		"var write = (*cobra.Command).OutOrStdout":                       true,
		"func send(c interface{ OutOrStdout() io.Writer }) {}":           true,
		`var m = reflect.ValueOf(c).MethodByName("OutOrStdout")`:         true,
		"var w = cmd.OutOrStderr() // where OutOrStdout would be wrong":  false,
		"/* OutOrStdout is Emit's. */ var file = streams.Stdout":         false,
		`var help = "the rendering goes to stdout, narration to stderr"`: false,
	} {
		if got := namesOutOrStdout([]byte("package probe\n" + source)); got != want {
			t.Errorf("%s: %t, want %t", source, got, want)
		}
	}

	var users []string
	for _, file := range goFiles(t) {
		source, err := os.ReadFile(filepath.Join(repositoryRoot, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		if namesOutOrStdout(source) {
			users = append(users, file)
		}
	}
	if want := []string{"cmd/internal/cli/output.go"}; !slices.Equal(users, want) {
		t.Errorf("a result reaches stdout through cli.Emit alone, and these files name OutOrStdout: %v, want %v", users, want)
	}
}

// region HELPER FUNCTIONS

// goFiles lists every Go file of the repository but the tests, and the folders that Go passes over: `testdata`, and those
// whose name starts with a dot.
//
// Parameters:
//   - `t`: the test harness.
//
// Returns:
//   - `[]string`: each path from the repository's root, with slashes, in order.
func goFiles(t *testing.T) []string {

	t.Helper()

	var files []string
	err := fs.WalkDir(os.DirFS(repositoryRoot), ".", func(path string, entry fs.DirEntry, err error) error {
		switch name := entry.Name(); {
		case err != nil:
			return err
		case entry.IsDir() && path != "." && (strings.HasPrefix(name, ".") || name == "testdata"):
			return fs.SkipDir
		case !entry.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go"):
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 100 {
		t.Fatalf("%d Go files, so the walk looks at too little", len(files))
	}

	return files
}

// namesOutOrStdout reports whether the code of a Go file has the word `OutOrStdout`, in a name or in a string.
//
// Parameters:
//   - `source`: the file.
//
// Returns:
//   - `bool`: true when it has.
func namesOutOrStdout(source []byte) bool {

	files := token.NewFileSet()
	var words scanner.Scanner
	words.Init(files.AddFile("", files.Base(), len(source)), source, nil, 0)

	for {
		_, kind, word := words.Scan()
		if kind == token.EOF {
			return false
		}
		if (kind == token.IDENT || kind == token.STRING) && strings.Contains(word, "OutOrStdout") {
			return true
		}
	}
}

// readLinterConfig reads the linter's settings for this repository.
//
// Parameters:
//   - `t`: the test harness.
//
// Returns:
//   - `linterConfig`: the settings.
func readLinterConfig(t *testing.T) linterConfig {

	t.Helper()

	source, err := os.ReadFile(filepath.Join(repositoryRoot, ".golangci.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var config linterConfig
	settings := yaml.NewDecoder(bytes.NewReader(source))
	settings.KnownFields(true)
	if err := settings.Decode(&config); err != nil {
		t.Fatalf("a setting that these tests don't judge: %v", err)
	}

	return config
}

// endregion
