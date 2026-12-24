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
// changes nothing there, and records the link. A link to a template isn't one the deploy would make, because it renders
// a copy there. So that link is the user's, and the record doesn't hold it.
func TestExecute_SkipRecordsTheLinkItWouldMake(t *testing.T) {

	for name, wouldMake := range map[string]bool{".vimrc": true, ".vimrc.tmpl": false} {
		t.Run(name, func(t *testing.T) {

			cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh"})
			source, link := filepath.Join(project, name), filepath.Join(home, ".vimrc")
			writeFile(t, source, "vim")
			if err := os.Symlink(source, link); err != nil {
				t.Fatal(err)
			}
			cfg.Conflict = op.ConflictSkip
			mustDeploy(t, cfg)

			assertLinksTo(t, link, source)
			if held := recordHolds(t, link); held != wouldMake {
				t.Errorf("the record holds %s: %t, want %t", link, held, wouldMake)
			}
		})
	}
}

// TestExecute_EachPolicyWhereADirectoryGoes proves what a deploy does with something of the user's that stands where a
// file's directory goes (#822, #831, #1262).
//
// Whatever stands there is in the way, and so is a link that leads to a directory. `stop` refuses and names it once,
// though two files go there. `skip` leaves it alone, and leaves both files out. `replace` archives it and makes the
// directory. Under the last two, the deploy places its other file. What the user keeps at the end of their link stays.
func TestExecute_EachPolicyWhereADirectoryGoes(t *testing.T) {

	elsewhere := filepath.Join("code", "app")
	occupants := []struct {
		name     string
		endpoint func(home string) string // the endpoint of the user's link; nil when the user has a file there
	}{
		{name: "a link to a directory", endpoint: func(string) string { return elsewhere }},
		{name: "an absolute link", endpoint: func(home string) string { return filepath.Join(home, elsewhere) }},
		{name: "a dead link", endpoint: func(string) string { return "nowhere" }},
		{name: "a file"},
	}
	for _, policy := range []op.ConflictPolicy{op.ConflictStop, op.ConflictSkip, op.ConflictReplace} {
		for _, c := range occupants {
			t.Run(fmt.Sprintf("%s, %s", policy, c.name), func(t *testing.T) {

				cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh"})
				writeFile(t, filepath.Join(home, elsewhere, "theirs"), "the user's")
				directory := filepath.Join(home, ".app")
				if c.endpoint == nil {
					writeFile(t, directory, "the user's")
				} else if err := os.Symlink(c.endpoint(home), directory); err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{".app/config", ".app/other", ".vimrc"} {
					writeFile(t, filepath.Join(project, filepath.FromSlash(name)), "the layer's")
				}

				narration := captureNarration(t)
				cfg.Conflict = policy
				commitLayer(t, cfg)
				_, err := deployOnce(t, cfg)

				target := filepath.Join(directory, "config")
				switch policy {
				case op.ConflictStop:
					if err == nil || strings.Count(err.Error(), "  "+directory+"\n") != 1 {
						t.Errorf("the deploy: %v, want a refusal that names %s once", err, directory)
					}
				case op.ConflictSkip:
					if err != nil || !strings.Contains(narration.String(), target) {
						t.Errorf("the deploy: %v, want it to name %s:\n%s", err, target, narration.String())
					}
				case op.ConflictReplace:
					if err != nil {
						t.Errorf("the deploy: %v", err)
					}
				}

				if policy == op.ConflictReplace {
					assertHolds(t, target, "the layer's")
					if info, err := os.Lstat(directory); err != nil || !info.IsDir() {
						t.Errorf("%s isn't a directory (err %v), want one in place of the user's", directory, err)
					}
				} else if c.endpoint == nil {
					assertHolds(t, directory, "the user's")
				} else if endpoint, err := os.Readlink(directory); err != nil || endpoint != c.endpoint(home) {
					t.Errorf("%s links to %q (err %v), want the user's own link", directory, endpoint, err)
				}
				if held := recordHolds(t, target); held != (policy == op.ConflictReplace) {
					t.Errorf("the record holds %s: %t", target, held)
				}
				if held := recordHolds(t, filepath.Join(home, ".vimrc")); held != (policy != op.ConflictStop) {
					t.Errorf("the record holds the deploy's other file: %t", held)
				}
				assertGone(t, filepath.Join(home, elsewhere, "config"))
				assertHolds(t, filepath.Join(home, elsewhere, "theirs"), "the user's")
			})
		}
	}
}

// TestExecute_ALinkAboveAFilesDirectory proves that a deploy follows the user's link when it stands higher up a file's
// path, and that writ's own link there leads to the layer's file (#1265).
//
// The user's directory sits deeper than their link. The run is confined to the home and follows no absolute link, so
// one of those is in the way.
func TestExecute_ALinkAboveAFilesDirectory(t *testing.T) {

	for _, policy := range []op.ConflictPolicy{op.ConflictStop, op.ConflictSkip} {
		for _, absolute := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, absolute: %t", policy, absolute), func(t *testing.T) {

				cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh"})
				kept, link := filepath.Join(home, "code", "app"), filepath.Join(home, ".app")
				if err := os.MkdirAll(kept, 0o755); err != nil {
					t.Fatal(err)
				}
				endpoint := filepath.Join("code", "app")
				if absolute {
					endpoint = kept
				}
				if err := os.Symlink(endpoint, link); err != nil {
					t.Fatal(err)
				}

				writeFile(t, filepath.Join(project, ".app", "sub", "config"), "the layer's")
				cfg.Conflict = policy
				commitLayer(t, cfg)
				_, err := deployOnce(t, cfg)

				if refused := absolute && policy == op.ConflictStop; !refused {
					if err != nil {
						t.Errorf("the deploy: %v", err)
					}
				} else if err == nil || !strings.Contains(err.Error(), "  "+link+"\n") {
					t.Errorf("the deploy: %v, want a refusal that names %s", err, link)
				}
				if absolute {
					assertGone(t, filepath.Join(kept, "sub"))
				} else {
					assertHolds(t, filepath.Join(link, "sub", "config"), "the layer's")
				}
				if got, err := os.Readlink(link); err != nil || got != endpoint {
					t.Errorf("%s links to %q (err %v), want the user's own link", link, got, err)
				}
			})
		}
	}
}

// TestExecute_AHomeThatIsALink proves that a deploy places files in a home that the user reaches through a link, and
// leaves the link alone.
//
// The link sits deeper than the home, and the layer lies outside it. So a path counted from the link leads nowhere.
func TestExecute_AHomeThatIsALink(t *testing.T) {

	cfg, project, home := departureFixture(t, map[string]string{".zshrc": "zsh"})
	removeFile(t, filepath.Join(project, ".zshrc"))
	mustDeploy(t, cfg)

	linked := filepath.Join(filepath.Dir(home), "links", "to", "home")
	if err := os.MkdirAll(filepath.Dir(linked), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, linked); err != nil {
		t.Fatal(err)
	}
	cfg.LayerSources[0].TargetRoot = linked
	for _, name := range []string{".vimrc", ".config/app/config"} {
		writeFile(t, filepath.Join(project, filepath.FromSlash(name)), "the layer's")
	}
	for range 2 {
		mustDeploy(t, cfg)
		assertHolds(t, filepath.Join(home, ".vimrc"), "the layer's")
		assertHolds(t, filepath.Join(home, ".config", "app", "config"), "the layer's")
	}
	if endpoint, err := os.Readlink(linked); err != nil || endpoint != home {
		t.Errorf("%s links to %q (err %v), want the user's own link", linked, endpoint, err)
	}
}

// TestExecute_PlacesFilesBelowALinkedSystemDirectory proves that a link below a directory of the system's that is
// itself a link leads to the layer's file, under the default policy (#1265).
//
// The system scope's root is laid out like a Mac's, whose /etc is a link to private/etc. The next deploy accepts the
// link as writ's own.
func TestExecute_PlacesFilesBelowALinkedSystemDirectory(t *testing.T) {

	cfg, _, home := departureFixture(t, map[string]string{".zshrc": "zsh"})
	layer, system := cfg.LayerSources[0].Path, filepath.Join(filepath.Dir(home), "system")
	writeFile(t, filepath.Join(system, "private", "etc", "paths.d", "theirs"), "the system's")
	if err := os.Symlink(filepath.Join("private", "etc"), filepath.Join(system, "etc")); err != nil {
		t.Fatal(err)
	}
	sources := filepath.Join(layer, "System")
	writeFile(t, filepath.Join(sources, "myproj", "etc", "paths.d", "local"), "the layer's")
	cfg.LayerSources = append(cfg.LayerSources, tree.LayerSource{
		Layer: "personal", Path: layer, SourceRoot: sources, OriginRoot: sources, TargetRoot: system, TargetName: "System",
	})

	for range 2 {
		mustDeploy(t, cfg)
		assertHolds(t, filepath.Join(system, "etc", "paths.d", "local"), "the layer's")
	}
	if endpoint, err := os.Readlink(filepath.Join(system, "etc")); err != nil || filepath.IsAbs(endpoint) {
		t.Errorf("the system's etc leads to %q (err %v), want its own link", endpoint, err)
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
