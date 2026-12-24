// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package deploy_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
	"github.com/NobleFactor/devlore-cli/cmd/internal/lorepackage"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/adopt"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/deploy"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/readback"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/segment"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/tree"
	"github.com/NobleFactor/devlore-cli/pkg/op"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/file"
	"github.com/NobleFactor/devlore-cli/pkg/sink"
	"github.com/NobleFactor/devlore-cli/pkg/status"
)

// The tests in this file are the rows of #960's test plan that deploy twice: each deploys a project from a layer,
// changes its sources or its targets, and deploys again. departure_plan_test.go holds the rows that read the plan
// alone.

// placement is a file that a deploy places.
type placement struct {
	name    string // the case's name
	source  string // the source, relative to the project
	content string // the source's content
	target  string // the target, relative to the home
}

// sandboxRoot makes a temporary root for a home and its layers, and points writ's own directories into that home.
//
// Git reads no configuration of the user's or the system's.
//
// Parameters:
//   - `t`: the test.
//
// Returns:
//   - `string`: the root; the home is at <root>/home.
func sandboxRoot(t *testing.T) string {

	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"state", "config", "data", "cache"} {
		t.Setenv("XDG_"+strings.ToUpper(name)+"_HOME", filepath.Join(root, "home", ".xdg", name))
	}

	empty := filepath.Join(root, "gitconfig")
	writeFile(t, empty, "")
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	t.Setenv("GIT_CONFIG_SYSTEM", empty)
	return root
}

// runGit runs git in a directory, with an identity to commit with.
//
// Parameters:
//   - `t`: the test.
//   - `dir`: the directory.
//   - `args`: git's arguments.
func runGit(t *testing.T, dir string, args ...string) {

	t.Helper()

	full := append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@invalid"}, args...)
	if output, err := exec.CommandContext(t.Context(), "git", full...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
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

// commitLayer commits every change in the layer, since a deploy plans from the commit.
//
// Parameters:
//   - `t`: the test.
//   - `cfg`: the deploy configuration, whose first source is in the layer.
func commitLayer(t *testing.T, cfg *deploy.Config) {

	t.Helper()

	layer := cfg.LayerSources[0].Path
	runGit(t, layer, "add", "--all")
	runGit(t, layer, "commit", "--quiet", "--allow-empty", "--message", "a change")
}

// deployOnce deploys the layer as it's committed.
//
// A deploy pins its layers by rewriting their sources, so each one gets its own copy of the configuration.
//
// Parameters:
//   - `t`: the test.
//   - `cfg`: the deploy configuration.
//
// Returns:
//   - `[]*op.Graph`: the plan, under a dry run.
//   - `error`: the deploy's error.
func deployOnce(t *testing.T, cfg *deploy.Config) ([]*op.Graph, error) {

	t.Helper()

	once := *cfg
	once.LayerSources = slices.Clone(cfg.LayerSources)
	return deploy.Execute(context.Background(), &once)
}

// mustDeploy commits the layer and deploys, and fails the test when the deploy fails.
//
// Parameters:
//   - `t`: the test.
//   - `cfg`: the deploy configuration.
func mustDeploy(t *testing.T, cfg *deploy.Config) {

	t.Helper()

	commitLayer(t, cfg)
	if _, err := deployOnce(t, cfg); err != nil {
		t.Fatalf("deploy: %v", err)
	}
}

// departureFixture lays out a personal layer beside a home, with one project in it, and deploys the project once.
//
// The layer holds a file of another project too, so its Home directory stays in the commit when the project's last file
// leaves (#819).
//
// Parameters:
//   - `t`: the test.
//   - `files`: the project's files, content by path relative to the project.
//
// Returns:
//   - `cfg`: the configuration that deployed the project.
//   - `project`: the project's directory in the layer.
//   - `home`: the target root.
func departureFixture(t *testing.T, files map[string]string) (cfg *deploy.Config, project, home string) {

	t.Helper()

	return departureFixtureAt(t, "personal", files)
}

// departureFixtureAt is [departureFixture] with the layer at a path the test names.
//
// Parameters:
//   - `t`: the test.
//   - `at`: the layer's path, relative to the sandbox root; the home is at home.
//   - `files`: the project's files, content by path relative to the project.
//
// Returns:
//   - `cfg`: the configuration that deployed the project.
//   - `project`: the project's directory in the layer.
//   - `home`: the target root.
func departureFixtureAt(
	t *testing.T, at string, files map[string]string,
) (cfg *deploy.Config, project, home string) {

	t.Helper()

	root := sandboxRoot(t)
	layer := filepath.Join(root, filepath.FromSlash(at))
	sources := filepath.Join(layer, "Home")
	project = filepath.Join(sources, "myproj")
	home = filepath.Join(root, "home")

	writeFile(t, filepath.Join(sources, "other", ".other"), "another project's")
	for name, content := range files {
		writeFile(t, filepath.Join(project, filepath.FromSlash(name)), content)
	}
	runGit(t, layer, "init", "--quiet")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg = &deploy.Config{
		Registry: lorepackage.New("test", nil, t.TempDir()),
		LayerSources: []tree.LayerSource{{
			Layer: "personal", Path: layer, SourceRoot: sources, OriginRoot: sources, TargetRoot: home, TargetName: "Home",
		}},
		Projects: []string{"myproj"},
		Segments: segment.Segments{{Name: "OS", Value: "Darwin"}},
	}
	mustDeploy(t, cfg)
	return cfg, project, home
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

// captureNarration records what writ tells the user until the test ends.
//
// Parameters:
//   - `t`: the test.
//
// Returns:
//   - `*bytes.Buffer`: what writ said so far.
func captureNarration(t *testing.T) *bytes.Buffer {

	t.Helper()

	captured, narration := sink.Capture()
	previous := cli.UI()
	cli.SetUI(status.NewNarrator("writ", captured))
	t.Cleanup(func() { cli.SetUI(previous) })
	return narration
}

// copyCases returns the two copies writ judges by digest, a rendered template and a decrypted secret.
//
// It puts the key that decrypts the secret in the environment.
//
// Parameters:
//   - `t`: the test.
//
// Returns:
//   - `[]placement`: the cases.
func copyCases(t *testing.T) []placement {

	t.Helper()

	secret, ageKey := writEncrypt(t, t.TempDir(), "secret.yaml", []byte("credential: hello world\n"))
	t.Setenv("SOPS_AGE_KEY", ageKey)

	return []placement{
		{name: "rendered template", source: ".gitconfig.tmpl", content: "os={{ .Segments.OS }}", target: ".gitconfig"},
		{name: "decrypted secret", source: "secret.yaml.sops", content: string(secret), target: "secret.yaml"},
	}
}

// sourcesOf returns the sources of some placements as files of a project, with one more file that stays a link.
//
// Parameters:
//   - `cases`: the placements.
//
// Returns:
//   - `map[string]string`: the files, content by path relative to the project.
func sourcesOf(cases []placement) map[string]string {

	files := map[string]string{".zshrc": "zsh"}
	for _, c := range cases {
		files[c.source] = c.content
	}
	return files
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

// TestExecute_KeepsTheUsersLinkToADirectory proves that a removal never deletes the user's link to a directory, and
// never fails the deploy over one (#1264).
//
// The user moves a directory that writ made and links it back, and then the files in it lose their sources. The deploy
// removes what still stands as writ made it, if the run can reach it. It leaves the rest: a link that leads somewhere
// else since the move, and anything past an absolute link, which no run follows.
func TestExecute_KeepsTheUsersLinkToADirectory(t *testing.T) {

	cases := []struct {
		name     string // the directory, below the home
		kept     string // where the user keeps it, relative to the sandbox root
		absolute bool
		removed  map[string]bool // the files that the deploy removes
	}{
		{name: ".beside", kept: "home/beside", removed: map[string]bool{"link": true, "copy": true}},
		{name: ".down", kept: "home/code/down", removed: map[string]bool{"copy": true}},
		{name: ".absolute", kept: "home/absolute", absolute: true},
		{name: ".outside", kept: "disk/outside", absolute: true},
	}
	files := map[string]string{".zshrc": "zsh"}
	for _, c := range cases {
		files[c.name+"/sub/link"], files[c.name+"/sub/copy.tmpl"] = "a link", "a copy"
	}
	cfg, project, home := departureFixture(t, files)

	endpoints := make(map[string]string)
	for _, c := range cases {
		kept := filepath.Join(filepath.Dir(home), filepath.FromSlash(c.kept))
		if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(home, c.name), kept); err != nil {
			t.Fatal(err)
		}
		endpoints[c.name] = kept
		if !c.absolute {
			endpoints[c.name] = strings.TrimPrefix(kept, home+string(filepath.Separator))
		}
		if err := os.Symlink(endpoints[c.name], filepath.Join(home, c.name)); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"link", "copy.tmpl"} {
			removeFile(t, filepath.Join(project, c.name, "sub", name))
		}
	}
	mustDeploy(t, cfg)

	for _, c := range cases {
		directory := filepath.Join(home, c.name)
		if got, err := os.Readlink(directory); err != nil || got != endpoints[c.name] {
			t.Errorf("%s leads to %q (err %v), want the user's link to %s", directory, got, err, endpoints[c.name])
		}
		for _, name := range []string{"link", "copy"} {
			_, err := os.Lstat(filepath.Join(filepath.Dir(home), filepath.FromSlash(c.kept), "sub", name))
			if removed := errors.Is(err, os.ErrNotExist); removed != c.removed[name] {
				t.Errorf("%s: the deploy removed the %s: %t (err %v), want %t", c.name, name, removed, err, c.removed[name])
			}
			if target := filepath.Join(directory, "sub", name); recordHolds(t, target) {
				t.Errorf("the record still holds %s, which the deploy no longer places", target)
			}
		}
	}
}

// TestExecute_RemovesACopyWhoseSourceLeft proves that a deploy removes a copy whose source left its layer.
func TestExecute_RemovesACopyWhoseSourceLeft(t *testing.T) {

	cases := copyCases(t)
	cfg, project, home := departureFixture(t, sourcesOf(cases))
	for _, c := range cases {
		if _, err := os.Stat(filepath.Join(home, c.target)); err != nil {
			t.Fatalf("the first deploy placed no %s: %v", c.name, err)
		}
		removeFile(t, filepath.Join(project, c.source))
	}
	mustDeploy(t, cfg)

	for _, c := range cases {
		target := filepath.Join(home, c.target)
		assertGone(t, target)
		if recordHolds(t, target) {
			t.Errorf("the record still holds %s, a %s", target, c.name)
		}
	}
}

// TestExecute_LeavesAnEditedCopy proves that a deploy leaves a copy the user edited.
//
// The copy's digest isn't the recorded one, so the record stops claiming it.
func TestExecute_LeavesAnEditedCopy(t *testing.T) {

	cases := copyCases(t)
	cfg, project, home := departureFixture(t, sourcesOf(cases))
	for _, c := range cases {
		writeFile(t, filepath.Join(home, c.target), "edited by hand")
		removeFile(t, filepath.Join(project, c.source))
	}
	mustDeploy(t, cfg)

	for _, c := range cases {
		target := filepath.Join(home, c.target)
		content, err := os.ReadFile(target)
		if err != nil || string(content) != "edited by hand" {
			t.Errorf("the edited %s = %q (err %v), want the user's content left", c.name, content, err)
		}
		if recordHolds(t, target) {
			t.Errorf("the record still claims %s, which the user edited", target)
		}
	}
}

// TestExecute_RedeploysOverItsOwnCopy proves that a deploy under `stop` accepts a copy writ made.
//
// It needs the digest of a decrypted secret in the record, as its removal does.
func TestExecute_RedeploysOverItsOwnCopy(t *testing.T) {

	cases := copyCases(t)
	cfg, _, home := departureFixture(t, sourcesOf(cases))
	mustDeploy(t, cfg)

	for _, c := range cases {
		if !recordHolds(t, filepath.Join(home, c.target)) {
			t.Errorf("the record lost %s, a %s", c.target, c.name)
		}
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

	commitLayer(t, cfg)
	cfg.DryRun = true
	graphs, err := deployOnce(t, cfg)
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

	commitLayer(t, cfg)
	if _, err := deployOnce(t, cfg); err == nil {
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
// The scope fails and unwinds, and the deploy names the file that still stands. Once the directory is writable, the
// next deploy removes the file, and the directories the removal empties.
func TestExecute_AFailedRemovalKeepsTheRecord(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", ".config/app/app.conf": "app"})
	source := filepath.Join(project, ".config", "app", "app.conf")
	removeFile(t, source)
	restore := makeReadOnly(t, filepath.Join(home, ".config", "app"))

	narration := captureNarration(t)
	commitLayer(t, cfg)
	if _, err := deployOnce(t, cfg); err == nil {
		t.Fatal("the deploy removed a link from a read-only directory; want the scope to fail")
	}

	departed := filepath.Join(home, ".config", "app", "app.conf")
	if _, standing, _ := strings.Cut(narration.String(), "still in place"); !strings.Contains(standing, departed) {
		t.Errorf("the failed deploy doesn't say that %s is still in place:\n%s", departed, narration.String())
	}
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

// TestExecute_ArchivesUnderTheHome proves that a deploy writes nowhere but under its target root (2.4, 4.5).
//
// The layer lies outside the home, as a sandbox's base layer does, and nobody can write to the directory above both.
// One deploy removes a link and a copy, re-points a link whose source moved, and renders a changed template. It
// archives each of the four under the home.
func TestExecute_ArchivesUnderTheHome(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{
		".zshrc": "zsh", ".link": "a link", ".copy.tmpl": "a copy", ".moves": "a link", ".changes.tmpl": "v1",
	})
	removeFile(t, filepath.Join(project, ".link"))
	removeFile(t, filepath.Join(project, ".copy.tmpl"))
	removeFile(t, filepath.Join(project, ".moves"))
	moved := filepath.Join(project+".Darwin", ".moves")
	writeFile(t, moved, "a link")
	writeFile(t, filepath.Join(project, ".changes.tmpl"), "v2")
	makeReadOnly(t, filepath.Dir(home))
	mustDeploy(t, cfg)

	assertGone(t, filepath.Join(home, ".link"))
	assertGone(t, filepath.Join(home, ".copy"))
	assertLinksTo(t, filepath.Join(home, ".moves"), moved)
	if content, err := os.ReadFile(filepath.Join(home, ".changes")); err != nil || string(content) != "v2" {
		t.Errorf("the deploy rendered %q (err %v), want v2", content, err)
	}
	if archived, err := os.ReadDir(filepath.Join(home, ".devlore", "recovery")); err != nil || len(archived) != 4 {
		t.Errorf("the home's recovery site holds %d file(s) (err %v), want the 4 the deploy removed or replaced",
			len(archived), err)
	}
}

// TestExecute_KeepsAnUncommittedAdoption proves that a deploy leaves an adopted file's link alone until it's committed.
//
// Under --allow-dirty the plan comes from the commit, which doesn't hold the file. The lifetime refers to the
// adoption's run for that file alone. The other file of the run is committed, then leaves the layer, and no later
// deploy brings it back into the record. The deploy after the commit still accepts the link as writ's own, under the
// default policy. The layer is inside the home, because an adoption writes to it under the home's root (#597).
func TestExecute_KeepsAnUncommittedAdoption(t *testing.T) {

	cfg, project, home := departureFixtureAt(t, "home/personal", map[string]string{".zshrc": "zsh"})
	layer := cfg.LayerSources[0].Path
	link, other := filepath.Join(home, ".vimrc"), filepath.Join(home, ".inputrc")
	writeFile(t, link, "vim")
	writeFile(t, other, "readline")
	adoption := &adopt.Config{
		Files: []string{link, other}, TargetRoot: home, Layer: "personal", LayerPath: layer, Project: "myproj",
	}
	if adopted, err := adopt.RunBatches(t.Context(), adoption, adopt.Collect(adoption)); err != nil || adopted != 2 {
		t.Fatalf("adopt: %d file(s), err %v", adopted, err)
	}
	runGit(t, layer, "add", filepath.Join(project, ".inputrc"))
	runGit(t, layer, "commit", "--quiet", "--message", "one of the two")

	cfg.AllowDirty = true
	for i, left := range []bool{false, true, true} {
		if i == 1 {
			removeFile(t, filepath.Join(project, ".inputrc"))
			runGit(t, layer, "commit", "--quiet", "--all", "--message", "it leaves")
		}
		if _, err := deployOnce(t, cfg); err != nil {
			t.Fatalf("deploy %d with --allow-dirty: %v", i+1, err)
		}
		assertLinksTo(t, link, filepath.Join(project, ".vimrc"))
		if !recordHolds(t, link) {
			t.Errorf("deploy %d dropped %s from the record, and its adoption isn't committed", i+1, link)
		}
		if held := recordHolds(t, other); held == left {
			t.Errorf("after deploy %d the record holds %s: %t, want %t", i+1, other, held, !left)
		}
	}

	cfg.AllowDirty = false
	mustDeploy(t, cfg)
	assertLinksTo(t, link, filepath.Join(project, ".vimrc"))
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
// Deploy sees the new file through the old link, and doesn't take it for an occupant. It removes the link before it
// makes the directory, so the new link lands in the target, and not, through the old link, in the layer. That holds at
// any depth. Under `skip` too, the plan makes the directory, with the mode a deploy gives one (#1262).
func TestExecute_ADepartedLinkGivesWayToADirectory(t *testing.T) {

	cases := []struct {
		name, source string
		policy       op.ConflictPolicy
	}{
		{name: "a file in it", source: ".tool/config"},
		{name: "a file deeper in it", source: ".tool/sub/config"},
		{name: "a file in it, under skip", source: ".tool/config", policy: op.ConflictSkip},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh", ".tool": "a file"})
			removeFile(t, filepath.Join(project, ".tool"))
			source := filepath.Join(project, filepath.FromSlash(c.source))
			writeFile(t, source, "now in a directory")
			cfg.Conflict = c.policy
			mustDeploy(t, cfg)

			if content, err := os.ReadFile(source); err != nil || string(content) != "now in a directory" {
				t.Fatalf("the deploy changed the layer's own file: %q (err %v)", content, err)
			}
			tool, err := os.Lstat(filepath.Join(home, ".tool"))
			if err != nil || !tool.IsDir() {
				t.Fatalf(".tool is not a directory after the deploy (err %v)", err)
			}
			if layer, err := os.Lstat(project); err != nil || tool.Mode() != layer.Mode() {
				t.Errorf(".tool has mode %v, want %v, as a directory made with 0755 (err %v)", tool.Mode(), layer.Mode(), err)
			}
			assertLinksTo(t, filepath.Join(home, filepath.FromSlash(c.source)), source)
		})
	}
}
