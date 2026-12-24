// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package fsroot_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/NobleFactor/devlore-cli/pkg/fsroot"
)

// The tests in this file prove that the system follows a link to where writ means it to lead, whatever links stand on
// the way (#1265).

// TestEndpoint proves that a link with the endpoint leads to its target, and that LeadsTo recognizes the endpoint, also
// when it judges from a wider root.
//
// The home "plain" is a directory beside the layer. The home "linked" is a link to a directory that sits deeper, as a
// home on another disk can be. In each, the user keeps the directory "app" elsewhere, and links it back. The link
// "above" stands above a home and the layer alike, as /var does on macOS, so it changes no endpoint.
func TestEndpoint(t *testing.T) {

	base := t.TempDir()
	deep := filepath.Join(base, "disk", "homes", "user")
	for _, home := range []string{filepath.Join(base, "plain"), deep} {
		for _, name := range []string{"own", "config/kept", "code/deeper/app/kept"} {
			writeFixture(t, home, filepath.FromSlash(name), "the home's")
		}
		if err := os.Symlink(filepath.Join("code", "deeper", "app"), filepath.Join(home, "app")); err != nil {
			t.Fatal(err)
		}
	}
	for link, endpoint := range map[string]string{"linked": deep, "above": base} {
		if err := os.Symlink(endpoint, filepath.Join(base, link)); err != nil {
			t.Fatal(err)
		}
	}
	writeFixture(t, filepath.Join(base, "layer"), "file", "the layer's")

	for i, c := range []struct{ home, below, target, want string }{
		{home: "plain", below: ".", target: "layer/file", want: "../layer/file"},
		{home: "plain", below: "config", target: "layer/file", want: "../../layer/file"},
		{home: "plain", below: "app", target: "layer/file", want: "../../../../layer/file"},
		{home: "plain", below: "app", target: "plain/own", want: "../../../own"},
		{home: "linked", below: ".", target: "layer/file", want: "../../../layer/file"},
		{home: "linked", below: "config", target: "layer/file", want: "../../../../layer/file"},
		{home: "linked", below: "app", target: "layer/file", want: "../../../../../../layer/file"},
		{home: "linked", below: "config", target: "linked/own", want: "../own"},
		{home: "linked", below: "app", target: "linked/own", want: "../../../own"},
		{home: "above/plain", below: "config", target: "above/layer/file", want: "../../layer/file"},
	} {
		t.Run(fmt.Sprintf("%s in %s to %s", c.below, c.home, c.target), func(t *testing.T) {

			home, target := filepath.Join(base, filepath.FromSlash(c.home)), filepath.Join(base, filepath.FromSlash(c.target))
			directory := filepath.Join(home, c.below)
			endpoint, err := fsroot.Endpoint(home, directory, target)
			if err != nil || endpoint != filepath.FromSlash(c.want) {
				t.Fatalf("Endpoint() = %q, %v; want %s", endpoint, err, c.want)
			}

			link := filepath.Join(directory, fmt.Sprintf("link-%d", i))
			if err := os.Symlink(endpoint, link); err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			if content, err := os.ReadFile(link); err != nil || !bytes.Equal(content, want) {
				t.Errorf("the link leads to %q (err %v), want %q", content, err, want)
			}

			other := filepath.Join(base, "layer", "other")
			for _, root := range []string{home, base} {
				for _, stored := range []string{endpoint, target} {
					if !fsroot.LeadsTo(root, directory, stored, target) || fsroot.LeadsTo(root, directory, stored, other) {
						t.Errorf("from the root %s, %s doesn't lead to %s alone", root, stored, target)
					}
				}
			}
		})
	}
}

// TestEndpoint_OutsideTheRoot proves that nothing leads to a target from a directory outside the root, or from a
// missing one.
func TestEndpoint_OutsideTheRoot(t *testing.T) {

	base := t.TempDir()
	home, target := filepath.Join(base, "home"), filepath.Join(base, "layer", "file")
	for _, directory := range []string{home, filepath.Join(base, "elsewhere")} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join("..", "elsewhere"), filepath.Join(home, "out")); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"out", "..", "missing"} {
		directory := filepath.Join(home, name)
		if endpoint, err := fsroot.Endpoint(home, directory, target); err == nil {
			t.Errorf("Endpoint from %s = %q, want an error", name, endpoint)
		}
		if endpoint := filepath.Join("..", "layer", "file"); fsroot.LeadsTo(home, directory, endpoint, target) {
			t.Errorf("%s leads from %s to the target, want no judgment outside the root", endpoint, name)
		}
	}
}
