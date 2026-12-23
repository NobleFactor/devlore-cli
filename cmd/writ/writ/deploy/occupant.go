// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package deploy

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/readback"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/tree"
	"github.com/NobleFactor/devlore-cli/pkg/fsroot"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/file"
)

// region HELPER FUNCTIONS

// isBlocked reports whether something stands in the way of the directory a planned file goes into (#1262).
//
// The nearest thing on the directory's path decides. A directory isn't in the way, and neither is a link that the run
// can follow to one. The run is confined to the target root, and follows no link that's absolute or leads out of it.
//
// Parameters:
//   - `targetRoot`: the target root of the file's scope.
//   - `directory`: the absolute path of the directory, at or below the target root.
//
// Returns:
//   - `bool`: true when the run can't place a file in the directory.
func isBlocked(targetRoot, directory string) bool {

	root, err := fsroot.OpenExisting(targetRoot)
	if err != nil {
		return false // The run opens the same root, and reports the error.
	}

	//nolint:errcheck // diagnose-ignored-error: it's only read; see docs/architecture/2.8-eventing-infrastructure.md
	defer root.Close()

	// The target root stands, so the walk up ends there at the latest.
	nearest := directory
	for {
		if _, err := os.Lstat(nearest); err == nil {
			break
		}
		nearest = filepath.Dir(nearest)
	}

	info, err := root.Stat(root.NewPath(nearest))
	return err != nil || !info.IsDir()
}

// isOccupied reports whether a planned target holds something that isn't as writ made it.
//
// The record decides, by [readback.Entry.AsRecorded]. A link whose literal endpoint is the recorded source is writ's
// own, resolved or dangling, and so is a file whose digest is the recorded one. An update in place isn't a conflict, so
// deploy replaces writ's own output under every policy (phase-8 step 49, #883). An empty record vouches for nothing.
// What stands below a file the same graph removes doesn't count, because the graph removes the link it's seen through
// first (#960).
//
// Parameters:
//   - `target`: the planned target.
//   - `removals`: the entries whose files the target's graph removes.
//   - `record`: the record this deploy replaces.
//
// Returns:
//   - `bool`: true when the target holds something writ didn't make, or something the user changed since.
func isOccupied(target string, removals []readback.Entry, record *readback.Inventory) bool {

	if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) || isBelowRemoval(target, removals) {
		return false
	}

	entry, known := record.Entries[target]
	return !known || !entry.AsRecorded()
}

// isSkipped reports whether a deploy under `skip` leaves a planned file out, because something is in its way (#1262).
//
// Either the target is occupied, or something stands where the file's directory goes. A link that already is the one
// the deploy would make isn't in the way, whoever made it. The run changes nothing there, and the record holds it.
//
// Parameters:
//   - `f`: the tree entry.
//   - `targetRoot`: the target root of the entry's scope.
//   - `removals`: the entries whose files the entry's graph removes.
//   - `record`: the record this deploy replaces.
//
// Returns:
//   - `bool`: true when the deploy leaves the file out.
func isSkipped(
	f *tree.FileEntry, targetRoot string, removals []readback.Entry, record *readback.Inventory,
) bool {

	if isBelowRemoval(f.Target, removals) {
		return false // The graph clears the way first.
	}
	if isBlocked(targetRoot, filepath.Dir(f.Target)) {
		return true
	}

	link := readback.Entry{Target: f.Target, Source: f.Origin, Action: string(file.Link)}
	return isOccupied(f.Target, removals, record) && (runReads(f) || !link.AsRecorded())
}

// endregion
