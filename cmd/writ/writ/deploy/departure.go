// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package deploy

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/readback"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/tree"
	"github.com/NobleFactor/devlore-cli/pkg/op"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/file"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/plan"
)

// Departure is one entry of the replaced record whose target the plan no longer names (#960).
type Departure struct {

	// Entry is the replaced record's entry.
	Entry readback.Entry

	// Fate is what the deploy does with the entry's file.
	Fate DepartureFate
}

// region SUPPORTING TYPES

// DepartureFate is what a deploy does with a departed file.
type DepartureFate int

const (
	// DepartureRemoved means the deploy removes the file, which stands as writ made it.
	DepartureRemoved DepartureFate = iota

	// DepartureChanged means the deploy leaves the file, which isn't as writ made it, and the record stops claiming it.
	DepartureChanged

	// DepartureGone means the file is already gone, and its entry leaves the record.
	DepartureGone

	// DepartureKept means the deploy leaves the file alone, and its lifetime still refers to the run that made it,
	// because under --allow-dirty the source is a file in its layer's working tree. The plan comes from the pinned
	// commit, so a file adopted and not yet committed would otherwise look departed (ruled 2026-12-22).
	DepartureKept
)

// endregion

// region HELPER FUNCTIONS

// claimDeployed mints the claim for a deployed entry, asserting the kind writ put there.
//
// A linked entry claims a symbolic link and a copied entry claims a regular file, so that pre-flight
// judges what the run actually expects to find. Without the assertion the claim would be unasserted and
// any entry at the path would satisfy it — including one the user substituted.
//
// Parameters:
//   - `environment`: the planning runtime environment.
//   - `deployedAction`: the action that put the entry there, as recorded in the inventory.
//   - `rel`: the target's plan-space path.
//
// Returns:
//   - `file.Resource`: the kinded claim.
//   - `error`: a construction failure.
func claimDeployed(environment *op.RuntimeEnvironment, deployedAction, rel string) (file.Resource, error) {

	if deployedAction == string(file.Link) {
		return file.DiscoverSymbolicLink(environment, rel)
	}

	return file.DiscoverRegular(environment, rel)
}

// classifyRecord reads the record this deploy replaces against the plan.
//
// The new deployment is the record (#913), so every entry whose target the plan doesn't name is a departure, with its
// fate: one whose source left its layer, and one from a layer the user unset or a segment this deploy leaves out.
//
// Parameters:
//   - `pin`: the layer-pinning results; their dirty layers decide which departures are kept.
//   - `record`: the record this deploy replaces; nil when nothing is deployed.
//   - `files`: the plan's tree entries, across every scope.
//
// Returns:
//   - `[]Departure`: the departures, in target order.
func classifyRecord(pin *PinInfo, record *readback.Inventory, files []*tree.FileEntry) []Departure {

	if record == nil {
		return nil
	}

	planned := make(map[string]bool, len(files))
	for _, f := range files {
		planned[f.Target] = true
	}

	var departures []Departure
	for _, target := range slices.Sorted(maps.Keys(record.Entries)) {
		if !planned[target] {
			entry := record.Entries[target]
			departures = append(departures, Departure{Entry: entry, Fate: departureFate(pin, &entry)})
		}
	}
	return departures
}

// departureFate decides what the deploy does with one departed file.
//
// Parameters:
//   - `pin`: the layer-pinning results.
//   - `entry`: the departed entry.
//
// Returns:
//   - `DepartureFate`: the fate.
func departureFate(pin *PinInfo, entry *readback.Entry) DepartureFate {

	if !entry.AsRecorded() {
		if _, err := os.Lstat(entry.Target); errors.Is(err, os.ErrNotExist) {
			return DepartureGone
		}
		return DepartureChanged
	}

	if slices.Contains(pin.DirtyLayers, entry.Layer) {
		if info, err := os.Lstat(entry.Source); err == nil && !info.IsDir() {
			return DepartureKept
		}
	}

	return DepartureRemoved
}

// isBelowRemoval reports whether a path lies below a file its own graph removes, such as a link to a directory.
//
// A graph runs its removals first, so what stands at such a path is gone before the graph writes there. A removal in
// another graph gives no such order.
//
// Parameters:
//   - `path`: the absolute path to judge.
//   - `targets`: the targets of the path's graph, each true when the graph removes it, as [plannedTargets] reads them.
//
// Returns:
//   - `bool`: true when the graph removes a file whose path is a directory above it.
func isBelowRemoval(path string, targets map[string]bool) bool {

	for target, removed := range targets {
		if removed && strings.HasPrefix(path, target+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// keptRuns names the runs that made the files the deploy keeps, so that its lifetime refers to them.
//
// Parameters:
//   - `departures`: the departures.
//
// Returns:
//   - `[]string`: the graph checksum of each such run.
func keptRuns(departures []Departure) []string {

	var kept []string
	for i := range departures {
		if departures[i].Fate == DepartureKept {
			kept = append(kept, departures[i].Entry.GraphChecksum)
		}
	}
	return kept
}

// planRemoval plans the removal of one recorded file.
//
// It adds the removal to the graph's `files` annotation, so the fold drops the entry when the removal succeeds. The
// removal is a `file.remove`, which archives the file to the recovery site. **Its claim asserts the kind writ placed**,
// which makes on_missing=ignore safe: ignore forgives a target the user removed, and a target the user replaced with
// another kind is a claim mismatch, which stops under every policy ([op.ErrClaimKindMismatch]). Deploy plans a removal
// only for an entry that stands as writ made it; the kinded claim guards the time between planning and the run.
//
// Parameters:
//   - `provider`: the plan provider to register the removal into.
//   - `entry`: the recorded entry whose file to remove.
//   - `boundary`: the directory up to which to remove the parent directories the removal empties.
//   - `fileMetas`: the graph's `files` annotation, keyed by unit ID.
//
// Returns:
//   - `error`: when the target lies outside the run root, or the claim or the plan fails.
func planRemoval(provider *plan.Provider, entry *readback.Entry, boundary string, fileMetas map[string]any) error {

	environment := provider.RuntimeEnvironment()

	rel, err := PlanSpacePath(environment, entry.Target)
	if err != nil {
		return err
	}

	target, err := claimDeployed(environment, entry.Action, rel)
	if err != nil {
		return fmt.Errorf("claim %s: %w", entry.Target, err)
	}

	invocation, err := provider.Plan(file.Remove, nil, map[string]any{
		"target":     target,
		"on_missing": "ignore",
		"prune":      true,
		"boundary":   boundary,
	})
	if err != nil {
		return fmt.Errorf("plan %s %s: %w", file.Remove, entry.Target, err)
	}

	fileMetas[invocation.Target.ID()] = map[string]any{
		"target":  entry.Target,
		"source":  entry.Source,
		"project": entry.Project,
		"layer":   entry.Layer,
		"action":  string(file.Remove),
	}
	return nil
}

// pruneBoundary returns the directory a removal prunes up to.
//
// It is the nearest directory above the file that the plan places a file under, or the entry's target root. A directory
// the plan needs is never removed and made again, which would lose the mode the user gave it.
//
// Parameters:
//   - `entry`: the entry to remove.
//   - `files`: the scope's planned tree entries.
//
// Returns:
//   - `string`: the directory pruning stops at.
func pruneBoundary(entry *readback.Entry, files []*tree.FileEntry) string {

	boundary := filepath.Dir(entry.Target)
	for boundary != entry.TargetRoot && boundary != filepath.Dir(boundary) {
		if slices.ContainsFunc(files, func(f *tree.FileEntry) bool {
			return strings.HasPrefix(f.Target, boundary+string(filepath.Separator))
		}) {
			break
		}
		boundary = filepath.Dir(boundary)
	}
	return boundary
}

// removalsByRoot groups the departures the deploy removes by recorded target root, in target order.
//
// A removal has to run before anything is placed under its root, so it joins the graph of that root, whatever name the
// record gives the scope.
//
// Parameters:
//   - `departures`: the departures, in target order.
//
// Returns:
//   - `map[string][]readback.Entry`: the entries to remove, by target root.
func removalsByRoot(departures []Departure) map[string][]readback.Entry {

	removals := make(map[string][]readback.Entry)
	for i := range departures {
		if departures[i].Fate == DepartureRemoved {
			root := departures[i].Entry.TargetRoot
			removals[root] = append(removals[root], departures[i].Entry)
		}
	}
	return removals
}

// endregion
