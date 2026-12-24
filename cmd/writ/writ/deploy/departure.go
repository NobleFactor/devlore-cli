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

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/readback"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/tree"
	"github.com/NobleFactor/devlore-cli/pkg/fsroot"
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
	// because under --allow-dirty the source is in its layer's working tree and not in the pinned commit. The plan comes
	// from that commit, so a file adopted and not yet committed would otherwise look departed (ruled 2026-12-22).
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
//   - `sources`: the layer sources, each rewritten onto its layer's pinned commit.
//   - `pin`: the layer-pinning results; with the sources, their dirty layers decide which departures are kept.
//   - `record`: the record this deploy replaces; empty when nothing is deployed.
//   - `files`: the plan's tree entries, across every scope.
//
// Returns:
//   - `[]Departure`: the departures, in target order.
func classifyRecord(
	sources []tree.LayerSource, pin *PinInfo, record *readback.Inventory, files []*tree.FileEntry,
) []Departure {

	planned := make(map[string]bool, len(files))
	for _, f := range files {
		planned[f.Target] = true
	}

	var departures []Departure
	for _, target := range slices.Sorted(maps.Keys(record.Entries)) {
		if !planned[target] {
			entry := record.Entries[target]
			departures = append(departures, Departure{Entry: entry, Fate: departureFate(sources, pin, &entry)})
		}
	}
	return departures
}

// departureFate decides what the deploy does with one departed file.
//
// The user can move a directory that writ made and link it back in a way that no run follows, as with an absolute link.
// What stands there then isn't where writ put it, and a removal would fail the scope on every deploy (#1264).
//
// Parameters:
//   - `sources`: the layer sources, each rewritten onto its layer's pinned commit.
//   - `pin`: the layer-pinning results.
//   - `entry`: the departed entry.
//
// Returns:
//   - `DepartureFate`: the fate.
func departureFate(sources []tree.LayerSource, pin *PinInfo, entry *readback.Entry) DepartureFate {

	if obstacleTo(entry.TargetRoot, filepath.Dir(entry.Target)) != "" || !entry.AsRecorded() {
		if _, err := os.Lstat(entry.Target); errors.Is(err, os.ErrNotExist) {
			return DepartureGone
		}
		return DepartureChanged
	}

	if slices.Contains(pin.DirtyLayers, entry.Layer) && isUncommitted(sources, entry) {
		return DepartureKept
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
//   - `removals`: the entries whose files the path's graph removes.
//
// Returns:
//   - `bool`: true when the graph removes a file whose path is a directory above it.
func isBelowRemoval(path string, removals []readback.Entry) bool {

	for i := range removals {
		if strings.HasPrefix(path, removals[i].Target+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// isUncommitted reports whether an entry's source is a file in its layer's working tree and not in the pinned commit.
//
// A source that the commit holds left the plan for another reason, such as a segment this deploy leaves out.
//
// Parameters:
//   - `sources`: the layer sources, each rewritten onto its layer's pinned commit.
//   - `entry`: the entry to judge.
//
// Returns:
//   - `bool`: true when only the working tree holds the source.
func isUncommitted(sources []tree.LayerSource, entry *readback.Entry) bool {

	if info, err := os.Lstat(entry.Source); err != nil || info.IsDir() {
		return false
	}
	for i := range sources {
		rel, within := fsroot.RelWithin(sources[i].OriginRoot, entry.Source)
		if within && sources[i].Layer == entry.Layer {
			_, err := os.Lstat(filepath.Join(sources[i].SourceRoot, filepath.FromSlash(rel)))
			return err != nil
		}
	}

	// No directory this deploy reads holds the source, so nothing says that the commit does. The file stays.
	return true
}

// keptRuns refers to the runs that made the files the deploy keeps, each for those files alone.
//
// Another file of such a run may have left the record since, and must not come back with it.
//
// Parameters:
//   - `current`: the lifetime this deploy replaces; nil when there is none.
//   - `departures`: the departures, in target order.
//
// Returns:
//   - `[]cli.LifetimeRun`: the references, in the write order of the runs.
func keptRuns(current *cli.Lifetime, departures []Departure) []cli.LifetimeRun {

	if current == nil {
		return nil
	}

	kept := make(map[string][]string)
	for i := range departures {
		if entry := &departures[i].Entry; departures[i].Fate == DepartureKept {
			kept[entry.GraphChecksum] = append(kept[entry.GraphChecksum], entry.Target)
		}
	}

	var references []cli.LifetimeRun
	for _, run := range current.Runs {
		if targets := kept[run.GraphChecksum]; len(targets) > 0 {
			run.Targets = targets
			references = append(references, run)
		}
	}
	return references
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
