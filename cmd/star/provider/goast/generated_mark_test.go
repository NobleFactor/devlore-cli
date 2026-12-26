// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package goast

import (
	"testing"

	"github.com/NobleFactor/devlore-cli/cmd/star/provider/goast/gosource"
)

// --- GeneratedMark ---

// TestGeneratedMark_ReadsFile proves that a script learns which program generated a file, or that nobody can tell.
func TestGeneratedMark_ReadsFile(t *testing.T) {

	path := writeTempGoFile(t, gosource.StarMark+"\n\npackage sample\n")
	if got, err := newTestProvider().GeneratedMark(path); got != gosource.StarMark || err != nil {
		t.Errorf("the mark is %q with the error %v, want %q", got, err, gosource.StarMark)
	}
	if got, err := newTestProvider().GeneratedMark(path + ".missing"); err == nil {
		t.Errorf("a file that isn't there has the mark %q, want an error", got)
	}
}
