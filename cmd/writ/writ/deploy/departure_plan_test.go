// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package deploy_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/internal/lorepackage"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/deploy"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/readback"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/segment"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/tree"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/file"
)

// The tests in this file are the rows of #960's test plan that read the plan alone: a deploy from the personal layer
// over a record made by hand, so no layer needs a git repository.

// recordedLink places a link as a deploy of myproj would have.
//
// Parameters:
//   - `t`: the test.
//   - `root`: the sandbox root; the link is at <root>/<scope, in lower case>/<name>.
//   - `layer`: the layer the entry records.
//   - `scope`: the scope the entry records.
//   - `name`: the link's name.
//   - `source`: the link's endpoint.
//
// Returns:
//   - `readback.Entry`: the link's entry.
func recordedLink(t *testing.T, root, layer, scope, name, source string) readback.Entry {

	t.Helper()

	targetRoot := filepath.Join(root, strings.ToLower(scope))
	target := filepath.Join(targetRoot, name)
	if err := os.MkdirAll(targetRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, target); err != nil {
		t.Fatal(err)
	}
	return readback.Entry{
		Target: target, Source: source, Action: string(file.Link), Scope: scope, Project: "myproj", Layer: layer,
		TargetRoot: targetRoot,
	}
}

// planPersonal plans a deploy of myproj from the personal layer's Home, over a record that holds one entry.
//
// Parameters:
//   - `t`: the test.
//   - `root`: the sandbox root; the layer's working tree is at <root>/personal.
//   - `read`: the Home directory the deploy reads, a pinned snapshot's or the working tree's own.
//   - `role`: the value of the segment ROLE; empty leaves it unset.
//   - `pin`: the layer-pinning results.
//   - `entry`: the entry the replaced record holds.
//
// Returns:
//   - `*deploy.BuildResult`: the plan.
func planPersonal(
	t *testing.T, root, read, role string, pin *deploy.PinInfo, entry readback.Entry,
) *deploy.BuildResult {

	t.Helper()

	layer := filepath.Join(root, "personal")
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &deploy.Config{
		Registry:   lorepackage.New("test", nil, t.TempDir()),
		SourceRoot: root,
		TargetRoot: home,
		LayerSources: []tree.LayerSource{{
			Layer: "personal", Path: layer, SourceRoot: read, OriginRoot: filepath.Join(layer, "Home"),
			TargetRoot: home, TargetName: "Home",
		}},
		Projects: []string{"myproj"},
		Segments: segment.Segments{
			{Name: "OS", Value: "Darwin"},
			{Name: "ROLE", Values: []string{"desktop", "server"}, Value: role},
		},
	}
	record := &readback.Inventory{Entries: map[string]readback.Entry{entry.Target: entry}}

	build, err := deploy.BuildGraphs(context.Background(), cfg, pin, record)
	if err != nil {
		t.Fatalf("BuildGraphs: %v", err)
	}
	if got := build.Graphs[0].Origin().Scope(); got != "Home" {
		t.Errorf("the deploy records the scope %q, want Home, as adopt does (#1257)", got)
	}
	roots := make(map[any]bool)
	for _, graph := range build.Graphs {
		targetRoot, _ := graph.Origin().Annotations().Get("target_root")
		if roots[targetRoot] {
			t.Errorf("two graphs share the root %v, so a removal can run after a file placed below it", targetRoot)
		}
		roots[targetRoot] = true
		if runRoot, _ := graph.Origin().Annotations().Get("run_root"); runRoot != targetRoot {
			t.Errorf("a graph of links runs under %v, want its target root %v: the layer lies outside it", runRoot, targetRoot)
		}
	}
	return build
}

// assertPlanned fails the test unless the plan removes an entry's file exactly when it should.
//
// Parameters:
//   - `t`: the test.
//   - `build`: the plan.
//   - `entry`: the entry the replaced record holds.
//   - `removed`: whether the plan should remove its file.
func assertPlanned(t *testing.T, build *deploy.BuildResult, entry *readback.Entry, removed bool) {

	t.Helper()

	if got := plansRemoval(build.Graphs, entry.Target); got != removed {
		t.Errorf("the plan removes %s: %t, want %t", entry.Target, got, removed)
	}
}

// --- BuildGraphs ---

// TestBuildGraphs_KeepsAnUncommittedAdoption proves that a dirty layer keeps the link of an adopted file.
//
// Under --allow-dirty the plan comes from the pinned commit, so a file adopted into the working tree and not yet
// committed looks dropped. The deploy keeps its link while the layer is dirty and only the working tree holds the
// source, as a file. It removes the link when the layer is clean, when the source is now a directory, because adopt
// leaves a file, and when the commit holds the source, which left the plan for another reason.
func TestBuildGraphs_KeepsAnUncommittedAdoption(t *testing.T) {

	dirty := []string{"personal"}
	cases := []struct {
		name    string
		source  string
		dirty   []string
		removed bool
	}{
		{name: "adopted, in a dirty layer", source: "myproj/.vimrc", dirty: dirty},
		{name: "adopted, in a clean layer", source: "myproj/.vimrc", removed: true},
		{name: "now a directory, in a dirty layer", source: "myproj/.tool", dirty: dirty, removed: true},
		{name: "committed, its segment left out", source: "myproj.desktop/.rc", dirty: dirty, removed: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			root := sandboxRoot(t)
			snapshot, working := filepath.Join(root, "snapshot", "Home"), filepath.Join(root, "personal", "Home")
			writeFile(t, filepath.Join(snapshot, "myproj", ".zshrc"), "committed")
			writeFile(t, filepath.Join(snapshot, "myproj.desktop", ".rc"), "committed")
			writeFile(t, filepath.Join(working, "myproj.desktop", ".rc"), "committed")
			writeFile(t, filepath.Join(working, "myproj", ".vimrc"), "adopted, not committed")
			writeFile(t, filepath.Join(working, "myproj", ".tool", "config"), "in a directory")

			source := filepath.Join(working, filepath.FromSlash(c.source))
			entry := recordedLink(t, root, "personal", "Home", filepath.Base(source), source)
			build := planPersonal(t, root, snapshot, "", &deploy.PinInfo{DirtyLayers: c.dirty}, entry)

			assertPlanned(t, build, &entry, c.removed)
			if kept := build.Departures[0].Fate == deploy.DepartureKept; kept == c.removed {
				t.Errorf("the deploy reports the file kept: %t, want %t", kept, !c.removed)
			}
		})
	}
}

// TestBuildGraphs_RemovesWhatTheNewDeploymentLacks proves that a deploy removes every recorded file its plan lacks.
//
// The new deployment is the record (#913), so it doesn't matter why the plan lacks the file.
func TestBuildGraphs_RemovesWhatTheNewDeploymentLacks(t *testing.T) {

	cases := []struct{ name, source, layer, scope, role string }{
		{name: "a file that left", source: "personal/Home/myproj/.rc", layer: "personal", scope: "Home"},
		{name: "a file that left, its scope named otherwise", source: "personal/Home/myproj/.rc", layer: "personal",
			scope: "home"},
		{name: "a layer the user unset", source: "team/Home/myproj/.rc", layer: "team", scope: "Home"},
		{name: "a segment left out", source: "personal/Home/myproj.desktop/.rc", layer: "personal", scope: "Home"},
		{name: "a segment set to another value", source: "personal/Home/myproj.desktop/.rc", layer: "personal",
			scope: "Home", role: "server"},
		{name: "a scope that left", source: "personal/System/myproj/.rc", layer: "personal", scope: "System"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {

			root := sandboxRoot(t)
			home := filepath.Join(root, "personal", "Home")
			writeFile(t, filepath.Join(home, "myproj", ".zshrc"), "zsh")

			entry := recordedLink(t, root, c.layer, c.scope, ".rc", filepath.Join(root, filepath.FromSlash(c.source)))
			build := planPersonal(t, root, home, c.role, &deploy.PinInfo{}, entry)

			assertPlanned(t, build, &entry, true)
		})
	}
}
