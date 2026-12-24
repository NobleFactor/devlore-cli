// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package decommission_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/internal/lorepackage"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/decommission"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/deploy"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/readback"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/segment"

	// Blank-import the op inventory so provider registration runs for planning and graph loading.
	_ "github.com/NobleFactor/devlore-cli/pkg/op/inventory"
)

// deployFixture runs one real deploy: a plain link at the target root and a template nested under .config/app.
//
// Parameters:
//   - `t`: the test.
//
// Returns:
//   - `sourceRoot`: the root of the sources, which holds the project myproj.
//   - `targetRoot`: the target root of the deploy.
func deployFixture(t *testing.T) (sourceRoot, targetRoot string) {

	t.Helper()

	root := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))

	sourceRoot = filepath.Join(root, "src")
	targetRoot = filepath.Join(root, "home")

	if err := os.MkdirAll(filepath.Join(sourceRoot, "myproj", ".config", "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(targetRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceRoot, "myproj", ".zshrc"), []byte("plain zsh"), 0o644); err != nil {
		t.Fatal(err)
	}
	template := []byte("os={{ .Segments.OS }}")
	nested := filepath.Join(sourceRoot, "myproj", ".config", "app", "config.tmpl")
	if err := os.WriteFile(nested, template, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &deploy.Config{
		Registry:   lorepackage.New("test", nil, t.TempDir()),
		SourceRoot: sourceRoot,
		TargetRoot: targetRoot,
		Projects:   []string{"myproj"},
		Segments:   segment.Segments{{Name: "OS", Value: "Darwin"}},
	}

	if _, err := deploy.Execute(context.Background(), cfg); err != nil {
		t.Fatalf("deploy fixture: %v", err)
	}

	return sourceRoot, targetRoot
}

// TestExecute_RemovesDeployedFiles decommissions the fixture project: the link and the rendered file are gone,
// the source is untouched, and the next fold shows an empty inventory (the removal folded).
func TestExecute_RemovesDeployedFiles(t *testing.T) {

	sourceRoot, targetRoot := deployFixture(t)

	_, err := decommission.Execute(context.Background(), &decommission.Config{Projects: []string{"myproj"}})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if _, err := os.Lstat(filepath.Join(targetRoot, ".zshrc")); !os.IsNotExist(err) {
		t.Errorf("link survives decommission (err %v)", err)
	}
	if _, err := os.Lstat(filepath.Join(targetRoot, ".config", "app", "config")); !os.IsNotExist(err) {
		t.Errorf("rendered file survives decommission (err %v)", err)
	}
	if _, err := os.Stat(filepath.Join(sourceRoot, "myproj", ".zshrc")); err != nil {
		t.Errorf("source disturbed: %v", err)
	}

	inventory, err := readback.Fold(context.Background())
	if err != nil {
		t.Fatalf("Fold after decommission: %v", err)
	}
	if len(inventory.Entries) != 0 {
		t.Errorf("inventory after decommission = %v, want empty", inventory.Entries)
	}
	if inventory.Runs != 2 {
		t.Errorf("Runs = %d, want 2 (deploy + decommission)", inventory.Runs)
	}
}

// TestExecute_PruneRemovesEmptyParents pins --prune: the emptied .config/app chain is removed up to the target
// root boundary.
func TestExecute_PruneRemovesEmptyParents(t *testing.T) {

	_, targetRoot := deployFixture(t)

	_, err := decommission.Execute(context.Background(),
		&decommission.Config{Projects: []string{"myproj"}, Prune: true})
	if err != nil {
		t.Fatalf("Execute --prune: %v", err)
	}

	if _, err := os.Lstat(filepath.Join(targetRoot, ".config")); !os.IsNotExist(err) {
		t.Errorf(".config survives --prune (err %v)", err)
	}
	if _, err := os.Stat(targetRoot); err != nil {
		t.Errorf("target root itself was pruned: %v", err)
	}
}

// TestExecute_PruneKeepsTheUsersLink proves that --prune leaves a link to a directory that the user keeps elsewhere
// (#1264).
//
// The user moves a directory that writ made and links it back. The directories that writ's files leave empty go, and
// the user's link and directory stay.
func TestExecute_PruneKeepsTheUsersLink(t *testing.T) {

	_, targetRoot := deployFixture(t)
	link, kept := filepath.Join(targetRoot, ".config"), filepath.Join(targetRoot, "kept")
	if err := os.Rename(link, kept); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("kept", link); err != nil {
		t.Fatal(err)
	}

	_, err := decommission.Execute(context.Background(),
		&decommission.Config{Projects: []string{"myproj"}, Prune: true})
	if err != nil {
		t.Fatalf("Execute --prune: %v", err)
	}

	if _, err := os.Lstat(filepath.Join(kept, "app")); !os.IsNotExist(err) {
		t.Errorf("kept/app survives --prune (err %v)", err)
	}
	if endpoint, err := os.Readlink(link); err != nil || endpoint != "kept" {
		t.Errorf(".config leads to %q (err %v), want the user's link left as it was", endpoint, err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("the user's directory: %v, want it left", err)
	}
}

// TestExecute_RefusesReplacedLink pins the unlink safety property: a deployed link the user replaced with a
// real file is refused, not deleted — the scope fails and the file survives.
func TestExecute_RefusesReplacedLink(t *testing.T) {

	_, targetRoot := deployFixture(t)

	linkPath := filepath.Join(targetRoot, ".zshrc")
	if err := os.Remove(linkPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(linkPath, []byte("hand-written now"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := decommission.Execute(context.Background(), &decommission.Config{Projects: []string{"myproj"}})
	if err == nil || !strings.Contains(err.Error(), "scope") {
		t.Fatalf("Execute over a replaced link = %v, want a scope failure", err)
	}

	content, readErr := os.ReadFile(linkPath)
	if readErr != nil || string(content) != "hand-written now" {
		t.Errorf("replaced file disturbed: %q (err %v)", content, readErr)
	}
}

// TestExecute_RefusesUnknownProject pins the zero-knowledge refusal.
func TestExecute_RefusesUnknownProject(t *testing.T) {

	deployFixture(t)

	_, err := decommission.Execute(context.Background(), &decommission.Config{Projects: []string{"nosuch"}})
	if err == nil || !strings.Contains(err.Error(), "no deployed files") {
		t.Errorf("Execute for an unknown project = %v, want the no-deployed-files refusal", err)
	}
}
