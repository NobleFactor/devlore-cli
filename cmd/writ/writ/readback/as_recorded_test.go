// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package readback_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/readback"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/file"
)

// TestAsRecorded_Link pins #883: a link is as recorded when its literal endpoint leads to the recorded source, whether
// or not that source exists; a link elsewhere and a non-link are not.
func TestAsRecorded_Link(t *testing.T) {

	root := t.TempDir()
	source := filepath.Join(root, "layer", "file")
	target := filepath.Join(root, "home", ".file")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	entry := readback.Entry{
		Target: target, Source: source, Action: string(file.Link), TargetRoot: filepath.Dir(target),
	}

	if entry.AsRecorded() {
		t.Error("an absent target reads as recorded")
	}

	if err := os.Symlink(filepath.Join("..", "layer", "file"), target); err != nil {
		t.Fatal(err)
	}
	if !entry.AsRecorded() {
		t.Error("a dangling link whose endpoint leads to the recorded source does not read as recorded (#883)")
	}

	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !entry.AsRecorded() {
		t.Error("a resolving link to the recorded source does not read as recorded")
	}

	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "layer", "other"), target); err != nil {
		t.Fatal(err)
	}
	if entry.AsRecorded() {
		t.Error("a link elsewhere reads as recorded")
	}

	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("hand-written"), 0o644); err != nil {
		t.Fatal(err)
	}
	if entry.AsRecorded() {
		t.Error("a regular file where the link was reads as recorded")
	}
}

// TestAsRecorded_LinkInALinkedDirectory proves that a link's endpoint counts from the directory that holds the link
// (#1265).
//
// The user keeps the directory of a target elsewhere, and links it back. The endpoint that would be right without the
// user's link leads somewhere else now, and a link whose directory left the home isn't as recorded.
func TestAsRecorded_LinkInALinkedDirectory(t *testing.T) {

	for _, c := range []struct {
		name     string
		kept     string // where the user keeps the directory, relative to the sandbox root
		endpoint string // the endpoint of the link in it
		want     bool
	}{
		{"it leads to the source", "home/code/app", "../../../layer/file", true},
		{"it led to the source before the move", "home/code/app", "../../layer/file", false},
		{"the directory is outside the home", "disk/app", "../../layer/file", false},
	} {
		t.Run(c.name, func(t *testing.T) {

			root := t.TempDir()
			home, kept := filepath.Join(root, "home"), filepath.Join(root, filepath.FromSlash(c.kept))
			for _, directory := range []string{home, kept} {
				if err := os.MkdirAll(directory, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for link, endpoint := range map[string]string{
				filepath.Join(home, ".app"): kept, filepath.Join(kept, "config"): filepath.FromSlash(c.endpoint),
			} {
				if err := os.Symlink(endpoint, link); err != nil {
					t.Fatal(err)
				}
			}

			entry := readback.Entry{
				Target: filepath.Join(home, ".app", "config"), Source: filepath.Join(root, "layer", "file"),
				Action: string(file.Link), TargetRoot: home,
			}
			if got := entry.AsRecorded(); got != c.want {
				t.Errorf("AsRecorded() = %t, want %t", got, c.want)
			}
		})
	}
}

// TestAsRecorded_Copy pins the copy half: as recorded when the target's digest is the recorded one; not when the
// content moved, and never when the record carries no digest to vouch with.
func TestAsRecorded_Copy(t *testing.T) {

	root := t.TempDir()
	target := filepath.Join(root, ".file")
	content := []byte("rendered")
	if err := os.WriteFile(target, content, 0o644); err != nil {
		t.Fatal(err)
	}

	entry := readback.Entry{Target: target, Action: string(file.Copy), RecordedDigest: readback.ContentDigest(content)}
	if !entry.AsRecorded() {
		t.Error("a copy with the recorded content does not read as recorded")
	}

	if err := os.WriteFile(target, []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	if entry.AsRecorded() {
		t.Error("an edited copy reads as recorded")
	}

	if (readback.Entry{Target: target, Action: string(file.Copy)}).AsRecorded() {
		t.Error("a record with no digest vouches for a copy")
	}
}
