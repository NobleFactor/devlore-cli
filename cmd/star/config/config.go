// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

// Package config provides unified configuration for star commands.
// Configuration is loaded from a hierarchy of config.yaml files:
//  1. ${GIT_TOPLEVEL}/star/config.yaml (project - highest priority)
//  2. ${XDG_CONFIG_HOME}/star/config.yaml (user defaults)
//  3. Extension defaults (from extension.yaml files)
package config

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/NobleFactor/devlore-cli/pkg/xdg"
	"github.com/go-git/go-git/v5"
)

// gitWorkspaceRoot caches the git repository root path.
// Empty string means not in a git repo (or git not available).
var (
	gitWorkspaceRoot     string
	gitWorkspaceRootOnce sync.Once
	gitWorkspaceRootSet  bool // true if explicitly set (for testing)
)

// initGitWorkspaceRoot finds the git repository root once using go-git.
//
// Returns:
//   - `string`: the root, or empty when the working directory isn't in a git repository.
func initGitWorkspaceRoot() string {
	gitWorkspaceRootOnce.Do(func() {
		if gitWorkspaceRootSet {
			return // Already set by SetGitWorkspaceRoot
		}

		// Start from current directory and search up for .git
		cwd, err := os.Getwd()
		if err != nil {
			gitWorkspaceRoot = ""
			return
		}

		// PlainOpenWithOptions with DetectDotGit walks up the directory tree
		repo, err := git.PlainOpenWithOptions(cwd, &git.PlainOpenOptions{
			DetectDotGit: true,
		})
		if errors.Is(err, git.ErrRepositoryNotExists) {
			gitWorkspaceRoot = ""
			return
		}
		if err != nil {
			gitWorkspaceRoot = unopenedRoot(cwd) // the repository is there, and go-git will not open it
			return
		}

		// Get the worktree to find the root path
		wt, err := repo.Worktree()
		if err != nil {
			gitWorkspaceRoot = ""
			return
		}

		gitWorkspaceRoot = wt.Filesystem.Root()
	})
	return gitWorkspaceRoot
}

// GitWorkspaceRoot returns the cached git repository root.
//
// Returns:
//   - `string`: the root, or empty when the working directory isn't in a git repository.
func GitWorkspaceRoot() string {
	return initGitWorkspaceRoot()
}

// SetGitWorkspaceRoot sets the git workspace root for testing.
// Do ResetGitWorkspaceRoot to restore normal behavior.
//
// Parameters:
//   - `path`: the root that GitWorkspaceRoot returns from then on.
func SetGitWorkspaceRoot(path string) {
	gitWorkspaceRoot = path
	gitWorkspaceRootSet = true
	gitWorkspaceRootOnce.Do(func() {}) // Mark as done
}

// ResetGitWorkspaceRoot resets the git workspace root cache.
// The next call to GitWorkspaceRoot will re-detect from git.
func ResetGitWorkspaceRoot() {
	gitWorkspaceRoot = ""
	gitWorkspaceRootSet = false
	gitWorkspaceRootOnce = sync.Once{}
}

// Source describes a configuration file location and whether it exists.
type Source struct {
	Path   string
	Exists bool
}

// userConfigPath returns the path to the user's config.yaml.
//
// Returns:
//   - `string`: the path, whether or not the file exists.
func userConfigPath() string {
	return xdg.ConfigPath("star", "config.yaml")
}

// projectConfigPath returns the path to the project's config.yaml.
//
// Returns:
//   - `string`: the path, whether or not the file exists, or empty outside a git repository.
func projectConfigPath() string {
	root := GitWorkspaceRoot()
	if root == "" {
		return ""
	}
	return filepath.Join(root, "star", "config.yaml")
}

// region HELPER FUNCTIONS

// unopenedRoot returns the root of the repository that holds `dir`, without opening the repository.
//
// The root is the nearest directory at or above `dir` that holds .git: a directory in a clone, a file in a linked
// worktree. go-git walks up the same way. Since v5.17 it then validates the repository's whole git config, and refuses
// to open one that names an extension it does not implement, as a partial clone's or a sparse checkout's does, or a
// branch that `gh pr checkout` set to follow a pull request. git accepts them all, and star needs the root alone.
//
// Parameters:
//   - `dir`: the directory to look up from, absolute.
//
// Returns:
//   - `string`: the root, or empty when neither `dir` nor any directory above it holds .git.
func unopenedRoot(dir string) string {

	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// endregion
