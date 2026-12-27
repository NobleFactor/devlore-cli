// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package registry

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestCurrentVersion_HidesNoFailure pins that a lookup which fails gives an error, never the answer for no version.
//
// HEAD has the newest version among its tags. `latest` marks a release and isn't a version, so it's no answer.
func TestCurrentVersion_HidesNoFailure(t *testing.T) {

	// Neither the user's Git configuration nor a repository around the temporary folder may change what git does.
	cache := t.TempDir()
	empty := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", empty)
	t.Setenv("GIT_CONFIG_SYSTEM", empty)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(cache))

	transport := newGitTransport(Config{})
	if got, err := transport.CurrentVersion(t.Context(), cache); err == nil {
		t.Errorf("a folder that isn't a repository gives %q, want an error", got)
	}

	git := func(args ...string) {
		t.Helper()
		author := []string{"-C", cache, "-c", "user.name=probe", "-c", "user.email=probe@example.com"}
		cmd := exec.CommandContext(t.Context(), "git", append(author, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "--initial-branch=probe")
	git("commit", "--allow-empty", "--message=one")

	for _, tagged := range []struct{ tag, want string }{
		{"", ""},
		{"latest", ""},
		{"v1.9.0", "v1.9.0"},
		{"v1.10.0", "v1.10.0"},
		{"v1.10.0-rc.1", "v1.10.0"},
	} {
		if tagged.tag != "" {
			git("tag", tagged.tag)
		}
		if got, err := transport.CurrentVersion(t.Context(), cache); err != nil || got != tagged.want {
			t.Errorf("after the tag %q, HEAD has the version %q (%v), want %q", tagged.tag, got, err, tagged.want)
		}
	}

	git("commit", "--allow-empty", "--message=two")
	if got, err := transport.CurrentVersion(t.Context(), cache); err != nil || got != "" {
		t.Errorf("a commit without a tag has the version %q (%v), want none", got, err)
	}
}
