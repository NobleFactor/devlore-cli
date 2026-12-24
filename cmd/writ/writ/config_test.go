// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package writ

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/internal/devlore"
)

// TestParseDeployConfig_RefusesALayerItCannotRead proves that a missing folder never passes for an unset layer (#960).
//
// Deploy removes an unset layer's files. A registered layer whose folder moved stops the deploy instead, which names
// the layer and where it points.
func TestParseDeployConfig_RefusesALayerItCannotRead(t *testing.T) {

	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	layers := devlore.WritLayersDir()
	if err := os.MkdirAll(layers, 0o755); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.Symlink(moved, filepath.Join(layers, "team")); err != nil {
		t.Fatal(err)
	}

	_, err := parseDeployConfig(newDeployCmd(), nil)
	if err == nil {
		t.Fatal("deploy took a registered layer whose folder is missing for an unset one")
	}
	if !strings.Contains(err.Error(), "team: "+moved) || strings.Contains(err.Error(), "base:") {
		t.Errorf("the refusal = %q, want it to name team and %s, and no unregistered layer", err, moved)
	}
}
