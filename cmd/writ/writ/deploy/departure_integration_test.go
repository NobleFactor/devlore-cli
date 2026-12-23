// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package deploy_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
	"github.com/NobleFactor/devlore-cli/cmd/internal/lorepackage"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/deploy"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/readback"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/segment"
	"github.com/NobleFactor/devlore-cli/pkg/op"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/file"
)

// The tests in this file are the rows of #960's test plan that deploy twice: each deploys a project, changes its
// sources or its targets, and deploys again. departure_plan_test.go holds the rows that read the plan alone.

// copyCase is a file deploy places as a copy.
type copyCase struct {
	name    string // the case's name
	source  string // the source, relative to the project
	content string // the source's content
	target  string // the target, relative to the home
}

// sandboxRoot makes a temporary root and points writ's homes into it.
//
// Parameters:
//   - `t`: the test.
//
// Returns:
//   - `string`: the root.
func sandboxRoot(t *testing.T) string {

	t.Helper()

	root := t.TempDir()
	for _, name := range []string{"state", "config", "data", "cache"} {
		t.Setenv("XDG_"+strings.ToUpper(name)+"_HOME", filepath.Join(root, name))
	}
	return root
}

// writeFile writes a file, making its directory.
//
// Parameters:
//   - `t`: the test.
//   - `path`: the file's path.
//   - `content`: its content.
func writeFile(t *testing.T, path, content string) {

	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// removeFile deletes a file: a source, as a commit that drops it does, or a target.
//
// Parameters:
//   - `t`: the test.
//   - `path`: the file's path.
func removeFile(t *testing.T, path string) {

	t.Helper()

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

// mustDeploy deploys, and fails the test when the deploy fails.
//
// Parameters:
//   - `t`: the test.
//   - `cfg`: the deploy configuration.
func mustDeploy(t *testing.T, cfg *deploy.Config) {

	t.Helper()

	if _, err := deploy.Execute(context.Background(), cfg); err != nil {
		t.Fatalf("deploy: %v", err)
	}
}

// departureFixture lays out a single-source project and deploys it once.
//
// Parameters:
//   - `t`: the test.
//   - `files`: the project's files, content by path relative to the project.
//
// Returns:
//   - `cfg`: the configuration that deployed the project.
//   - `project`: the project's directory.
//   - `home`: the target root.
func departureFixture(t *testing.T, files map[string]string) (cfg *deploy.Config, project, home string) {

	t.Helper()

	root := sandboxRoot(t)
	project = filepath.Join(root, "src", "myproj")
	home = filepath.Join(root, "home")

	for name, content := range files {
		writeFile(t, filepath.Join(project, filepath.FromSlash(name)), content)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg = &deploy.Config{
		Registry:   lorepackage.New("test", nil, t.TempDir()),
		SourceRoot: filepath.Dir(project),
		TargetRoot: home,
		Projects:   []string{"myproj"},
		Segments:   segment.Segments{{Name: "OS", Value: "Darwin"}},
	}
	mustDeploy(t, cfg)
	return cfg, project, home
}

// nameRecordedScope rewrites the current lifetime to carry its record under another scope name.
//
// Parameters:
//   - `t`: the test.
//   - `scope`: the name each entry gets.
func nameRecordedScope(t *testing.T, scope string) {

	t.Helper()

	record, err := readback.Fold(context.Background())
	if err != nil {
		t.Fatalf("Fold: %v", err)
	}
	lifetime, err := cli.CurrentLifetime()
	if err != nil {
		t.Fatalf("CurrentLifetime: %v", err)
	}
	lifetime.Runs = nil
	for target := range record.Entries {
		entry := cli.RecordEntry(record.Entries[target])
		entry.Scope = scope
		lifetime.Carried = append(lifetime.Carried, entry)
	}
	document, err := yaml.Marshal(lifetime)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(cli.LifetimesDir(), lifetime.ID+".yaml"), string(document))
}

// recordHolds reports whether the current record holds an entry for a target.
//
// Parameters:
//   - `t`: the test.
//   - `target`: the target's path.
//
// Returns:
//   - `bool`: true when the record holds it.
func recordHolds(t *testing.T, target string) bool {

	t.Helper()

	record, err := readback.Fold(context.Background())
	if err != nil {
		t.Fatalf("Fold: %v", err)
	}
	_, held := record.Entries[target]
	return held
}

// assertGone fails the test when anything stands at a path.
//
// Parameters:
//   - `t`: the test.
//   - `path`: the path.
func assertGone(t *testing.T, path string) {

	t.Helper()

	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s stands (err %v), want it removed", path, err)
	}
}

// assertLinksTo fails the test unless a path is a symbolic link with the given literal endpoint.
//
// Parameters:
//   - `t`: the test.
//   - `path`: the link's path.
//   - `endpoint`: the absolute endpoint it must name.
func assertLinksTo(t *testing.T, path, endpoint string) {

	t.Helper()

	got, err := os.Readlink(path)
	if err != nil {
		t.Fatalf("%s is not a link: %v", path, err)
	}
	if !filepath.IsAbs(got) {
		got = filepath.Join(filepath.Dir(path), got)
	}
	if filepath.Clean(got) != filepath.Clean(endpoint) {
		t.Errorf("%s links to %s, want %s", path, got, endpoint)
	}
}

// removalUnits counts the units whose `file.remove` succeeded across the current lifetime's runs.
//
// Parameters:
//   - `t`: the test.
//
// Returns:
//   - `int`: the count.
func removalUnits(t *testing.T) int {

	t.Helper()

	lifetime, err := cli.CurrentLifetime()
	if err != nil {
		t.Fatalf("CurrentLifetime: %v", err)
	}

	units := make(map[string]bool)
	for _, run := range lifetime.Runs {
		path := filepath.Join(cli.TracesDir(), strings.ReplaceAll(run.GraphChecksum, ":", "-"), run.TraceFile)
		trace, err := cli.LoadTrace(path)
		if err != nil {
			t.Fatalf("LoadTrace(%s): %v", path, err)
		}
		for _, receipt := range trace.Stack.Receipts() {
			if receipt.ForwardAction() == string(file.Remove) && receipt.Err() == nil {
				units[receipt.UnitID()] = true
			}
		}
	}
	return len(units)
}

// plansRemoval reports whether any of the graphs plans a `file.remove` of a target.
//
// Parameters:
//   - `graphs`: the planned graphs.
//   - `target`: the target's path.
//
// Returns:
//   - `bool`: true when one does.
func plansRemoval(graphs []*op.Graph, target string) bool {

	for _, graph := range graphs {
		annotation, _ := graph.Origin().Annotations().Get("files")
		metas, _ := annotation.(map[string]any)
		for _, meta := range metas {
			fields, _ := meta.(map[string]any)
			if fields["target"] == target && fields["action"] == string(file.Remove) {
				return true
			}
		}
	}
	return false
}

// makeReadOnly makes a directory of the test's own temporary tree refuse writes until the test restores it, or ends.
//
// It skips the test where a read-only directory refuses nothing: on Windows, and for root.
//
// Parameters:
//   - `t`: the test.
//   - `dir`: the directory.
//
// Returns:
//   - `restore`: makes the directory writable again, unless a deploy has removed it.
func makeReadOnly(t *testing.T, dir string) (restore func()) {

	t.Helper()

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a read-only directory to refuse a write")
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}

	restore = func() {
		if err := os.Chmod(dir, 0o755); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Errorf("make %s writable: %v", dir, err)
		}
	}
	t.Cleanup(restore)
	return restore
}

// copyCases returns the two copies writ judges by digest, a rendered template and a decrypted secret.
//
// It puts the key that decrypts the secret in the environment.
//
// Parameters:
//   - `t`: the test.
//
// Returns:
//   - `[]copyCase`: the cases.
func copyCases(t *testing.T) []copyCase {

	t.Helper()

	secret, ageKey := writEncrypt(t, t.TempDir(), "secret.yaml", []byte("credential: hello world\n"))
	t.Setenv("SOPS_AGE_KEY", ageKey)

	return []copyCase{
		{name: "rendered template", source: ".gitconfig.tmpl", content: "os={{ .Segments.OS }}", target: ".gitconfig"},
		{name: "decrypted secret", source: "secret.yaml.sops", content: string(secret), target: "secret.yaml"},
	}
}

// --- Execute ---

// TestExecute_RemovesALinkWhoseSourceLeft proves that a deploy removes a link whose source left its layer.
//
// One `file.remove` unit removes it, and the record no longer holds it.
func TestExecute_RemovesALinkWhoseSourceLeft(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", ".bashrc": "bash"})
	removeFile(t, filepath.Join(project, ".zshrc"))
	mustDeploy(t, cfg)

	link := filepath.Join(home, ".zshrc")
	assertGone(t, link)
	if recordHolds(t, link) {
		t.Errorf("the record still holds %s", link)
	}
	if got := removalUnits(t); got != 1 {
		t.Errorf("the deploy's traces hold %d successful file.remove unit(s), want 1", got)
	}
	if !recordHolds(t, filepath.Join(home, ".bashrc")) {
		t.Error("the record lost .bashrc, which the deploy still places")
	}
}

// TestExecute_LeavesALinkTheUserRepointed proves that a deploy leaves a link the user re-pointed.
//
// The link's source left its layer too. The record stops claiming the link.
func TestExecute_LeavesALinkTheUserRepointed(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", ".bashrc": "bash"})
	mine := filepath.Join(filepath.Dir(home), "mine", ".zshrc")
	writeFile(t, mine, "the user's own")
	link := filepath.Join(home, ".zshrc")
	removeFile(t, link)
	if err := os.Symlink(mine, link); err != nil {
		t.Fatal(err)
	}
	removeFile(t, filepath.Join(project, ".zshrc"))
	mustDeploy(t, cfg)

	assertLinksTo(t, link, mine)
	if recordHolds(t, link) {
		t.Errorf("the record still claims %s, which the user re-pointed", link)
	}
}

// TestExecute_RemovesACopyWhoseSourceLeft proves that a deploy removes a copy whose source left its layer.
func TestExecute_RemovesACopyWhoseSourceLeft(t *testing.T) {

	for _, c := range copyCases(t) {
		t.Run(c.name, func(t *testing.T) {

			cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", c.source: c.content})
			target := filepath.Join(home, c.target)
			if _, err := os.Stat(target); err != nil {
				t.Fatalf("the first deploy placed no copy: %v", err)
			}
			removeFile(t, filepath.Join(project, c.source))
			mustDeploy(t, cfg)

			assertGone(t, target)
			if recordHolds(t, target) {
				t.Errorf("the record still holds %s", target)
			}
		})
	}
}

// TestExecute_LeavesAnEditedCopy proves that a deploy leaves a copy the user edited.
//
// The copy's digest isn't the recorded one, so the record stops claiming it.
func TestExecute_LeavesAnEditedCopy(t *testing.T) {

	for _, c := range copyCases(t) {
		t.Run(c.name, func(t *testing.T) {

			cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", c.source: c.content})
			target := filepath.Join(home, c.target)
			writeFile(t, target, "edited by hand")
			removeFile(t, filepath.Join(project, c.source))
			mustDeploy(t, cfg)

			content, err := os.ReadFile(target)
			if err != nil || string(content) != "edited by hand" {
				t.Errorf("the edited copy = %q (err %v), want the user's content left", content, err)
			}
			if recordHolds(t, target) {
				t.Errorf("the record still claims %s, which the user edited", target)
			}
		})
	}
}

// TestExecute_RedeploysOverItsOwnCopy proves that a deploy under `stop` accepts a copy writ made.
//
// It needs the digest of a decrypted secret in the record, as its removal does.
func TestExecute_RedeploysOverItsOwnCopy(t *testing.T) {

	for _, c := range copyCases(t) {
		t.Run(c.name, func(t *testing.T) {

			cfg, _, home := departureFixture(t, map[string]string{c.source: c.content})
			mustDeploy(t, cfg)

			if !recordHolds(t, filepath.Join(home, c.target)) {
				t.Errorf("the record lost %s", c.target)
			}
		})
	}
}

// TestExecute_EveryPolicyRemovesDepartures proves that a removal doesn't depend on --conflict.
func TestExecute_EveryPolicyRemovesDepartures(t *testing.T) {

	for _, policy := range []op.ConflictPolicy{op.ConflictStop, op.ConflictSkip, op.ConflictReplace} {
		t.Run(policy.String(), func(t *testing.T) {

			cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", ".bashrc": "bash"})
			removeFile(t, filepath.Join(project, ".zshrc"))
			cfg.Conflict = policy
			mustDeploy(t, cfg)

			assertGone(t, filepath.Join(home, ".zshrc"))
		})
	}
}

// TestExecute_DryRunShowsRemovals proves that --dry-run plans a removal and changes nothing.
func TestExecute_DryRunShowsRemovals(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", ".bashrc": "bash"})
	removeFile(t, filepath.Join(project, ".zshrc"))
	before, err := cli.CurrentLifetime()
	if err != nil {
		t.Fatalf("CurrentLifetime: %v", err)
	}

	cfg.DryRun = true
	graphs, err := deploy.Execute(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Execute --dry-run: %v", err)
	}

	link := filepath.Join(home, ".zshrc")
	if !plansRemoval(graphs, link) {
		t.Errorf("the dry-run plan holds no file.remove of %s", link)
	}
	assertLinksTo(t, link, filepath.Join(project, ".zshrc"))
	after, err := cli.CurrentLifetime()
	if err != nil {
		t.Fatalf("CurrentLifetime: %v", err)
	}
	if after.ID != before.ID || len(after.Runs) != len(before.Runs) {
		t.Errorf("the dry run wrote to the store: lifetime %s with %d runs, want %s with %d",
			after.ID, len(after.Runs), before.ID, len(before.Runs))
	}
}

// TestExecute_AFailedScopeKeepsItsRecord proves that a scope that fails keeps every entry of the record.
//
// A render fails on a read-only directory, and the scope unwinds, with a removal and the directory it emptied. The next
// deploy under the default policy succeeds.
func TestExecute_AFailedScopeKeepsItsRecord(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{
		".zshrc":                  "zsh",
		".config/app/config.tmpl": "os={{ .Segments.OS }}",
		".config/gone/gone.conf":  "gone",
	})
	departed := filepath.Join(project, ".config", "gone", "gone.conf")
	removeFile(t, departed)
	writeFile(t, filepath.Join(project, ".config", "app", "config.tmpl"), "os={{ .Segments.OS }} v2")
	restore := makeReadOnly(t, filepath.Join(home, ".config", "app"))

	if _, err := deploy.Execute(context.Background(), cfg); err == nil {
		t.Fatal("the deploy rendered into a read-only directory; want the scope to fail")
	}

	assertLinksTo(t, filepath.Join(home, ".config", "gone", "gone.conf"), departed)
	for _, name := range []string{".zshrc", ".config/app/config", ".config/gone/gone.conf"} {
		if !recordHolds(t, filepath.Join(home, filepath.FromSlash(name))) {
			t.Errorf("the failed deploy dropped %s from the record", name)
		}
	}

	restore()
	mustDeploy(t, cfg)

	rendered, err := os.ReadFile(filepath.Join(home, ".config", "app", "config"))
	if err != nil || string(rendered) != "os=Darwin v2" {
		t.Errorf("the next deploy rendered %q (err %v), want %q", rendered, err, "os=Darwin v2")
	}
	assertGone(t, filepath.Join(home, ".config", "gone"))
}

// TestExecute_RemovesAScopesLastFile proves that a graph of removals alone removes a project's only file.
func TestExecute_RemovesAScopesLastFile(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh"})
	removeFile(t, filepath.Join(project, ".zshrc"))
	mustDeploy(t, cfg)

	link := filepath.Join(home, ".zshrc")
	assertGone(t, link)
	if recordHolds(t, link) {
		t.Errorf("the record still holds %s", link)
	}
}

// TestExecute_AFailedRemovalKeepsTheRecord proves that a removal that fails drops nothing from the record.
//
// The scope fails and unwinds. Once the directory is writable, the next deploy removes the file, and the directories
// the removal empties.
func TestExecute_AFailedRemovalKeepsTheRecord(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", ".config/app/app.conf": "app"})
	source := filepath.Join(project, ".config", "app", "app.conf")
	removeFile(t, source)
	restore := makeReadOnly(t, filepath.Join(home, ".config", "app"))

	if _, err := deploy.Execute(context.Background(), cfg); err == nil {
		t.Fatal("the deploy removed a link from a read-only directory; want the scope to fail")
	}

	departed := filepath.Join(home, ".config", "app", "app.conf")
	assertLinksTo(t, departed, source)
	for _, target := range []string{filepath.Join(home, ".zshrc"), departed} {
		if !recordHolds(t, target) {
			t.Errorf("the failed deploy dropped %s from the record", target)
		}
	}

	restore()
	mustDeploy(t, cfg)

	assertGone(t, filepath.Join(home, ".config"))
	if recordHolds(t, departed) {
		t.Errorf("the record still holds %s", departed)
	}
}

// TestExecute_LeavesAFileItCannotArchive proves that a departed file the deploy can't archive doesn't fail the deploy.
//
// The recovery site would go in a directory nobody can write to. The deploy places the new file, leaves the departed one
// and keeps its entry. Once the directory is writable, the next deploy removes the file.
func TestExecute_LeavesAFileItCannotArchive(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", ".profile": "profile"})
	source, arrival := filepath.Join(project, ".profile"), filepath.Join(project, ".vimrc")
	removeFile(t, source)
	writeFile(t, arrival, "vim")
	restore := makeReadOnly(t, filepath.Dir(home)) // the run's root, above the home and the sources
	mustDeploy(t, cfg)

	departed := filepath.Join(home, ".profile")
	assertLinksTo(t, departed, source)
	assertLinksTo(t, filepath.Join(home, ".vimrc"), arrival)
	if !recordHolds(t, departed) {
		t.Errorf("the deploy left %s and dropped it from the record", departed)
	}

	restore()
	mustDeploy(t, cfg)

	assertGone(t, departed)
	if recordHolds(t, departed) {
		t.Errorf("the record still holds %s", departed)
	}
}

// TestExecute_FailsWhenAFileItCannotArchiveIsInTheWay proves that a deploy never writes below a link it can't archive.
//
// The departed file became a directory, so its old link leads into the layer. Under every policy the scope fails, the
// link stands, and the layer keeps its own file.
func TestExecute_FailsWhenAFileItCannotArchiveIsInTheWay(t *testing.T) {

	for _, policy := range []op.ConflictPolicy{op.ConflictStop, op.ConflictSkip, op.ConflictReplace} {
		t.Run(policy.String(), func(t *testing.T) {

			cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", ".tool": "a file"})
			removeFile(t, filepath.Join(project, ".tool"))
			source := filepath.Join(project, ".tool", "config")
			writeFile(t, source, "now in a directory")
			cfg.Conflict = policy
			makeReadOnly(t, filepath.Dir(home))

			if _, err := deploy.Execute(context.Background(), cfg); err == nil {
				t.Error("the deploy succeeded with the old link in the way; want its scope to fail")
			}
			assertLinksTo(t, filepath.Join(home, ".tool"), filepath.Join(project, ".tool"))
			if content, err := os.ReadFile(source); err != nil || string(content) != "now in a directory" {
				t.Errorf("the deploy changed the layer's own file: %q (err %v)", content, err)
			}
		})
	}
}

// TestExecute_ReadsARecordWithNoCarriedEntries proves that a deploy reads a record with no `carried` key.
//
// Develop's build before #960 wrote such a record, and a first deploy still writes one. The next deploy, under the
// default policy, refuses nothing writ placed and removes nothing the plan still names. #864 was the failure: every
// link refused.
func TestExecute_ReadsARecordWithNoCarriedEntries(t *testing.T) {

	cfg, _, home := departureFixture(t, map[string]string{
		".zshrc": "zsh", ".gitconfig.tmpl": "os={{ .Segments.OS }}", ".config/app/app.conf": "app",
	})
	lifetime, err := cli.CurrentLifetime()
	if err != nil {
		t.Fatalf("CurrentLifetime: %v", err)
	}
	document, err := os.ReadFile(filepath.Join(cli.LifetimesDir(), lifetime.ID+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(document), "carried") {
		t.Fatalf("a first deploy wrote carried entries:\n%s", document)
	}

	mustDeploy(t, cfg)

	if got := removalUnits(t); got != 0 {
		t.Errorf("the next deploy removed %d file(s), want none", got)
	}
	for _, name := range []string{".zshrc", ".gitconfig", ".config/app/app.conf"} {
		target := filepath.Join(home, filepath.FromSlash(name))
		if _, err := os.Stat(target); err != nil {
			t.Errorf("%s is gone after the next deploy: %v", name, err)
		}
		if !recordHolds(t, target) {
			t.Errorf("the record lost %s", name)
		}
	}
}

// TestExecute_KeepsADirectoryThePlanNeeds proves that a removal leaves the directory a new file goes into.
//
// The only file in a private directory is renamed, and the directory keeps the mode the user gave it.
func TestExecute_KeepsADirectoryThePlanNeeds(t *testing.T) {

	if runtime.GOOS == "windows" {
		t.Skip("a directory has no mode bits to keep on Windows")
	}

	cfg, project, home := departureFixture(t, map[string]string{".private/old.conf": "old"})
	private := filepath.Join(home, ".private")
	if err := os.Chmod(private, 0o700); err != nil {
		t.Fatal(err)
	}
	removeFile(t, filepath.Join(project, ".private", "old.conf"))
	renamed := filepath.Join(project, ".private", "new.conf")
	writeFile(t, renamed, "new")
	mustDeploy(t, cfg)

	assertGone(t, filepath.Join(private, "old.conf"))
	assertLinksTo(t, filepath.Join(private, "new.conf"), renamed)
	info, err := os.Stat(private)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Errorf("the deploy left .private with mode %04o, want the user's 0700", got)
	}
}

// TestExecute_ADepartedLinkGivesWayToADirectory proves that a file can become a directory of the same name.
//
// Pre-flight sees the new file through the old link, and doesn't take it for an occupant. The deploy removes the link
// before it makes the directory, so the new link lands in the target, and not, through the old link, in the layer. That
// holds at any depth, and whatever name the record gives the scope: a removal joins the graph of its target root.
func TestExecute_ADepartedLinkGivesWayToADirectory(t *testing.T) {

	cases := []struct{ name, source, recordedScope string }{
		{name: "a file in it", source: ".tool/config"},
		{name: "a file deeper in it", source: ".tool/sub/config"},
		{name: "a record that names the scope otherwise", source: ".tool/sub/config", recordedScope: "other"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", ".tool": "a file"})
			if c.recordedScope != "" {
				nameRecordedScope(t, c.recordedScope)
			}
			removeFile(t, filepath.Join(project, ".tool"))
			source := filepath.Join(project, filepath.FromSlash(c.source))
			writeFile(t, source, "now in a directory")
			mustDeploy(t, cfg)

			if content, err := os.ReadFile(source); err != nil || string(content) != "now in a directory" {
				t.Fatalf("the deploy changed the layer's own file: %q (err %v)", content, err)
			}
			if info, err := os.Lstat(filepath.Join(home, ".tool")); err != nil || !info.IsDir() {
				t.Fatalf(".tool is not a directory after the deploy (err %v)", err)
			}
			assertLinksTo(t, filepath.Join(home, filepath.FromSlash(c.source)), source)
		})
	}
}
