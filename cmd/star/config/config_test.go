// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package config

import (
	"os"
	"path/filepath"
	"testing"
)

// writeGitDir writes the least that makes `root` a git repository: a HEAD, a config, and the objects and refs folders.
//
// Parameters:
//   - `t`: the test harness.
//   - `root`: the directory that becomes the repository's root.
//   - `gitConfig`: the text of .git/config.
func writeGitDir(t *testing.T, root, gitConfig string) {

	t.Helper()

	for _, dir := range []string{"objects", "refs"} {
		if err := os.MkdirAll(filepath.Join(root, ".git", dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}

	files := map[string]string{"HEAD": "ref: refs/heads/develop\n", "config": gitConfig}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, ".git", name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// --- GitWorkspaceRoot ---

// TestGitWorkspaceRoot_FindsTheRootWhateverTheGitConfigSays pins that star finds a repository's root, from a directory
// beneath it, whatever the repository's git config holds. git accepts each of these configs, and star reads none of
// them; go-git refuses to open every one but the plain clone since v5.17.
func TestGitWorkspaceRoot_FindsTheRootWhateverTheGitConfigSays(t *testing.T) {

	const core = "[core]\n\trepositoryformatversion = 1\n\tbare = false\n"

	configs := map[string]string{
		"a plain clone":       core,
		"a partial clone":     core + "[extensions]\n\tpartialClone = origin\n",
		"a sparse checkout":   core + "[extensions]\n\tworktreeConfig = true\n",
		"a relative worktree": core + "[extensions]\n\trelativeWorktrees = true\n",
		"gh pr checkout":      core + "[branch \"fix\"]\n\tremote = origin\n\tmerge = refs/pull/1/head\n",
		"rebase = merges":     core + "[branch \"develop\"]\n\tremote = origin\n\trebase = merges\n",
	}

	for name, gitConfig := range configs {
		t.Run(name, func(t *testing.T) {

			root := t.TempDir()
			writeGitDir(t, root, gitConfig)

			beneath := filepath.Join(root, "pkg", "deep")
			if err := os.MkdirAll(beneath, 0o750); err != nil {
				t.Fatal(err)
			}

			t.Chdir(beneath)
			ResetGitWorkspaceRoot()
			t.Cleanup(ResetGitWorkspaceRoot)

			got := GitWorkspaceRoot()
			if got == "" {
				t.Fatalf("no root found from %s", beneath)
			}

			// The same directory, however the platform spells a temporary path.
			want, err := os.Stat(root)
			if err != nil {
				t.Fatal(err)
			}
			found, err := os.Stat(got)
			if err != nil {
				t.Fatal(err)
			}
			if !os.SameFile(want, found) {
				t.Errorf("GitWorkspaceRoot() = %q, want %q", got, root)
			}
		})
	}
}

// TestGitWorkspaceRoot_OutsideARepositoryIsEmpty pins that a directory no repository holds has no root, and that a .git
// with no HEAD, which git does not take for a repository either, does not become one.
func TestGitWorkspaceRoot_OutsideARepositoryIsEmpty(t *testing.T) {

	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}

	t.Chdir(root)
	ResetGitWorkspaceRoot()
	t.Cleanup(ResetGitWorkspaceRoot)

	if got := GitWorkspaceRoot(); got != "" {
		t.Errorf("GitWorkspaceRoot() = %q in a directory that is not a repository, want empty", got)
	}
}
