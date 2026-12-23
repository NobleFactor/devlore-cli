// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package deploy_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/tree"
	"github.com/NobleFactor/devlore-cli/pkg/op"
)

// The tests in this file prove what a deploy under --conflict=skip does at a target that's already there (#1262). They
// deploy with the fixture of departure_integration_test.go.

// assertHolds fails the test unless a file holds the given content.
//
// Parameters:
//   - `t`: the test.
//   - `path`: the file's path.
//   - `want`: the content.
func assertHolds(t *testing.T, path, want string) {

	t.Helper()

	if content, err := os.ReadFile(path); err != nil || string(content) != want {
		t.Errorf("%s holds %q (err %v), want %q", path, content, err, want)
	}
}

// --- Execute ---

// TestExecute_SkipUpdatesWritsOwnFiles proves that a deploy under `skip` updates what stands as writ made it.
//
// A link whose source moved follows the source, and a template that changed is rendered again. The record vouches for
// both, so a deploy under the default policy accepts them.
func TestExecute_SkipUpdatesWritsOwnFiles(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{".moves": "a link", ".changes.tmpl": "v1"})
	removeFile(t, filepath.Join(project, ".moves"))
	moved := filepath.Join(project+".Darwin", ".moves")
	writeFile(t, moved, "a link")
	writeFile(t, filepath.Join(project, ".changes.tmpl"), "v2")
	cfg.Conflict = op.ConflictSkip
	mustDeploy(t, cfg)

	assertLinksTo(t, filepath.Join(home, ".moves"), moved)
	assertHolds(t, filepath.Join(home, ".changes"), "v2")

	cfg.Conflict = op.ConflictStop
	mustDeploy(t, cfg)
}

// TestExecute_SkipLeavesTheUsersFiles proves that a deploy under `skip` leaves a file writ didn't make, and doesn't
// claim it.
//
// The user's file stands where a link or a copy goes, or took the place of the one writ made. The record doesn't hold
// it, so a deploy under the default policy refuses over it. Once its source leaves the layer, no deploy removes it.
func TestExecute_SkipLeavesTheUsersFiles(t *testing.T) {

	cases := append(copyCases(t), placement{name: "link", source: ".vimrc", content: "vim", target: ".vimrc"})
	for _, c := range cases {
		for _, made := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, made by writ first: %t", c.name, made), func(t *testing.T) {

				files := map[string]string{".zshrc": "zsh"}
				if made {
					files[c.source] = c.content
				}
				cfg, project, home := departureFixture(t, files)
				source, target := filepath.Join(project, c.source), filepath.Join(home, c.target)
				if made {
					removeFile(t, target)
				}
				writeFile(t, source, c.content)
				writeFile(t, target, "the user's")

				cfg.Conflict = op.ConflictSkip
				mustDeploy(t, cfg)
				assertHolds(t, target, "the user's")
				if recordHolds(t, target) {
					t.Errorf("the record claims %s, which holds the user's file", target)
				}

				cfg.Conflict = op.ConflictStop
				if _, err := deployOnce(t, cfg); err == nil || !strings.Contains(err.Error(), target) {
					t.Errorf("a deploy under the default policy: %v, want a refusal that names %s", err, target)
				}

				removeFile(t, source)
				mustDeploy(t, cfg)
				assertHolds(t, target, "the user's")
			})
		}
	}
}

// TestExecute_SkipRecordsTheLinkItWouldMake proves that a link isn't in the way of itself.
//
// The link is the one the deploy would make, and the record doesn't hold it, as after a scope that failed. The deploy
// changes nothing there, and records the link.
func TestExecute_SkipRecordsTheLinkItWouldMake(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh"})
	source, link := filepath.Join(project, ".vimrc"), filepath.Join(home, ".vimrc")
	writeFile(t, source, "vim")
	if err := os.Symlink(source, link); err != nil {
		t.Fatal(err)
	}
	cfg.Conflict = op.ConflictSkip
	mustDeploy(t, cfg)

	assertLinksTo(t, link, source)
	if !recordHolds(t, link) {
		t.Errorf("the record doesn't hold %s, which is the link the deploy would make", link)
	}
}

// TestExecute_SkipLeavesWhatStandsForADirectory proves that a deploy under `skip` leaves what the user has where a
// directory goes.
//
// The deploy places its file through a link to a directory, if the run can follow it: the run is confined to the home,
// and follows no absolute link. It places nothing past a dead link or a file. Either way it places the other files.
func TestExecute_SkipLeavesWhatStandsForADirectory(t *testing.T) {

	cases := []struct {
		name     string
		endpoint func(home string) string // the endpoint of the user's link; nil when the user has a file there
		placed   bool
	}{
		{name: "a link to a directory", endpoint: func(string) string { return "elsewhere" }, placed: true},
		{name: "an absolute link", endpoint: func(home string) string { return filepath.Join(home, "elsewhere") }},
		{name: "a dead link", endpoint: func(string) string { return "nowhere" }},
		{name: "a file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh"})
			writeFile(t, filepath.Join(home, "elsewhere", "theirs"), "the user's")
			directory := filepath.Join(home, ".app")
			if c.endpoint == nil {
				writeFile(t, directory, "the user's")
			} else if err := os.Symlink(c.endpoint(home), directory); err != nil {
				t.Fatal(err)
			}

			for _, name := range []string{".app/config", ".vimrc"} {
				writeFile(t, filepath.Join(project, filepath.FromSlash(name)), "the layer's")
			}
			cfg.Conflict = op.ConflictSkip
			mustDeploy(t, cfg)

			if c.endpoint == nil {
				assertHolds(t, directory, "the user's")
			} else if endpoint, err := os.Readlink(directory); err != nil || endpoint != c.endpoint(home) {
				t.Errorf("%s links to %q (err %v), want the user's own link", directory, endpoint, err)
			}
			if held := recordHolds(t, filepath.Join(directory, "config")); held != c.placed {
				t.Errorf("the record holds the file past it: %t, want %t", held, c.placed)
			}
			if c.placed {
				assertLinksTo(t, filepath.Join(home, "elsewhere", "config"), filepath.Join(project, ".app", "config"))
			}
			assertLinksTo(t, filepath.Join(home, ".vimrc"), filepath.Join(project, ".vimrc"))
		})
	}
}

// TestExecute_SkipLeavesAScopeAlone proves that a deploy under `skip` doesn't run a scope with every target occupied.
//
// The deploy names each target it leaves. A Mac's own /etc/paths stands in the way like that, and only root can write
// there (#1253).
func TestExecute_SkipLeavesAScopeAlone(t *testing.T) {

	cfg, _, home := departureFixture(t, map[string]string{".zshrc": "zsh"})
	layer, system := cfg.LayerSources[0].Path, filepath.Join(filepath.Dir(home), "system")
	sources := filepath.Join(layer, "System")
	writeFile(t, filepath.Join(sources, "myproj", "etc", "paths"), "the layer's")
	target := filepath.Join(system, "etc", "paths")
	writeFile(t, target, "the system's")
	cfg.LayerSources = append(cfg.LayerSources, tree.LayerSource{
		Layer: "personal", Path: layer, SourceRoot: sources, OriginRoot: sources, TargetRoot: system, TargetName: "System",
	})
	narration := captureNarration(t)
	cfg.Conflict = op.ConflictSkip
	mustDeploy(t, cfg)

	assertHolds(t, target, "the system's")
	if !strings.Contains(narration.String(), target) {
		t.Errorf("the deploy doesn't say that it leaves %s:\n%s", target, narration.String())
	}
	lifetime, err := cli.CurrentLifetime()
	if err != nil {
		t.Fatalf("CurrentLifetime: %v", err)
	}
	if len(lifetime.Runs) != 1 || lifetime.Runs[0].Scope != "Home" {
		t.Errorf("the deploy ran %+v, want the Home scope alone", lifetime.Runs)
	}
}
