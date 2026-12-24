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

// isOccupied reports whether a planned target holds something that isn't as writ made it.
//
// The record decides, by [readback.Entry.AsRecorded]. A link whose literal endpoint leads to the recorded source is
// writ's own, resolved or dangling, and so is a file whose digest is the recorded one. An update in place isn't a
// conflict, so deploy replaces writ's own output under every policy (phase-8 step 49, #883). An empty record vouches
// for nothing.
//
// Parameters:
//   - `target`: the planned target.
//   - `record`: the record this deploy replaces.
//
// Returns:
//   - `bool`: true when the target holds something writ didn't make, or something the user changed since.
func isOccupied(target string, record *readback.Inventory) bool {

	if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
		return false
	}

	entry, known := record.Entries[target]
	return !known || !entry.AsRecorded()
}

// isSkipped reports whether a deploy under `skip` leaves a planned file out, because something is in its way (#1262).
//
// A link that already is the one the deploy would make isn't in the way, whoever made it. The run changes nothing
// there, and the record holds it.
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

	occupant := occupantOf(f, targetRoot, removals, record)
	if occupant != f.Target {
		return occupant != ""
	}

	link := readback.Entry{Target: f.Target, Source: f.Origin, Action: string(file.Link), TargetRoot: targetRoot}
	return runReads(f) || !link.AsRecorded()
}

// obstacleTo returns what keeps a run from reaching a directory, or "" when nothing does.
//
// The run is confined to the target root, and follows no link that's absolute or leads out of it. It can't make a
// directory past a file or a dead link either.
//
// Parameters:
//   - `targetRoot`: the target root of the scope.
//   - `directory`: the absolute path of the directory, at or below the target root; it need not exist.
//
// Returns:
//   - `string`: the path of the obstacle, the highest one.
func obstacleTo(targetRoot, directory string) string {

	root, err := fsroot.OpenExisting(targetRoot)
	if err != nil {
		return "" // The run opens the same root, and reports the error.
	}

	//nolint:errcheck // diagnose-ignored-error: it's only read; see docs/architecture/2.8-eventing-infrastructure.md
	defer root.Close()

	// The target root stands and is a directory, so each walk up ends there at the latest.
	nearest := directory
	for {
		if _, err := os.Lstat(nearest); err == nil {
			break
		}
		nearest = filepath.Dir(nearest)
	}

	obstacle := ""
	for {
		if info, err := root.Stat(root.NewPath(nearest)); err == nil && info.IsDir() {
			return obstacle
		}
		obstacle, nearest = nearest, filepath.Dir(nearest)
	}
}

// occupantOf returns what stands in the way of a planned file, or "" when nothing does (#822, #831).
//
// Whatever exists at a target is in the way, unless it's as writ made it, and the directory that a file goes into is a
// target too. So anything at that directory's path is in the way unless it's a directory: a file, or a link, whether
// it leads to a directory, to a file or to nothing. A link higher up the path isn't at a target. It's in the way only
// if the run can't follow it. The target root is never in the way, though a user can reach a home through a link.
//
// What stands below a file the same graph removes doesn't count, because the graph removes the link it's seen through
// first (#960).
//
// Parameters:
//   - `f`: the tree entry.
//   - `targetRoot`: the target root of the entry's scope.
//   - `removals`: the entries whose files the entry's graph removes.
//   - `record`: the record this deploy replaces.
//
// Returns:
//   - `string`: the path of the occupant: the file's target, its directory, or the obstacle on the way there.
func occupantOf(
	f *tree.FileEntry, targetRoot string, removals []readback.Entry, record *readback.Inventory,
) string {

	if isBelowRemoval(f.Target, removals) {
		return ""
	}

	directory := filepath.Dir(f.Target)
	if info, err := os.Lstat(directory); err == nil && !info.IsDir() && directory != filepath.Clean(targetRoot) {
		return directory
	}
	if obstacle := obstacleTo(targetRoot, directory); obstacle != "" {
		return obstacle
	}
	if isOccupied(f.Target, record) {
		return f.Target
	}
	return ""
}

// endregion
