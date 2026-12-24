// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package deploy

import (
	"fmt"
	"os"
	"strings"

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/tree"
	"github.com/NobleFactor/devlore-cli/pkg/op"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/encryption"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/file"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/pkg"
)

// reportContext narrates the planning context under --verbose.
//
// Parameters:
//   - `cfg`: the deploy configuration to narrate.
func reportContext(cfg *Config) {

	if len(cfg.LayerSources) > 0 {
		cli.Note("Layers: %d sources", len(cfg.LayerSources))
		for _, src := range cfg.LayerSources {
			cli.Note("  %s/%s: %s → %s", src.Layer, src.TargetName, src.SourceRoot, src.TargetRoot)
		}
	} else {
		cli.Note("Source: %s", cfg.SourceRoot)
		cli.Note("Target: %s", cfg.TargetRoot)
	}

	cli.Note("Projects: %v", cfg.Projects)
	cli.Note("Segments: %s", cfg.Segments.String())
}

// reportCollisions warns about the tree build's resolved source conflicts.
//
// Parameters:
//   - `cfg`: the deploy configuration (layer mode selects the message shape).
//   - `collisions`: the resolved collisions to report.
func reportCollisions(cfg *Config, collisions []tree.Collision) {

	if len(cfg.LayerSources) > 0 {
		cli.Warn("%d source collision(s), each taken from the directory applied later:", len(collisions))
		for i := range collisions {
			c := &collisions[i]
			cli.Warn("  %s: using %s (%s) [%s] over %s (%s) [%s]: %s",
				c.Target, c.Winner, c.WinnerDir, c.WinnerLayer, c.Loser, c.LoserDir, c.LoserLayer, c.Reason)
		}
		return
	}

	cli.Warn("%d source collision(s), each taken from the directory applied later:", len(collisions))
	for i := range collisions {
		c := &collisions[i]
		cli.Warn("  %s: using %s (%s) over %s (%s): %s", c.Target, c.Winner, c.WinnerDir, c.Loser, c.LoserDir,
			c.Reason)
	}
}

// reportManifests narrates the manifest merge's decisions at note level: every product more than one manifest
// claimed, with what the merge did, and every registry package deferred to the devlore provider (#877). A note is a
// decision the reader can act on but need not; the merge reports the fact and does not recommend (#814).
//
// Parameters:
//   - `duplicates`: the products more than one manifest claimed.
//   - `deferred`: the claims that resolve to registry packages.
func reportManifests(duplicates []Duplicate, deferred []Deferred) {

	for _, d := range duplicates {
		cli.Note("%s: claimed by %s; %s", d.Package, strings.Join(d.Manifests, ", "), strings.Join(d.Decisions, "; "))
	}

	for _, d := range deferred {
		cli.Note("%s is a devlore package, claimed by %s: writ does not deploy devlore packages yet (#877)",
			d.Package, strings.Join(d.Manifests, ", "))
	}
}

// reportDepartures narrates what the deploy does with each file its plan no longer names (#960).
//
// It says one count line per fate, then one line per file.
//
// Parameters:
//   - `departures`: the departures, in target order.
func reportDepartures(departures []Departure) {

	byFate := make(map[DepartureFate][]string)
	for i := range departures {
		byFate[departures[i].Fate] = append(byFate[departures[i].Fate], departures[i].Entry.Target)
	}

	reportTargets(cli.Note, byFate[DepartureRemoved],
		"%d file(s) writ placed and no longer deploys, planned for removal and archived to the recovery site:")
	reportTargets(cli.Warn, byFate[DepartureChanged],
		"%d file(s) writ no longer deploys aren't as writ made them: this deploy leaves them, and stops recording them:")
	reportTargets(cli.Note, byFate[DepartureGone],
		"%d file(s) writ no longer deploys are already gone: this deploy stops recording them:")
	reportTargets(cli.Note, byFate[DepartureKept],
		"%d file(s) writ placed have sources that aren't committed yet (--allow-dirty): leaving them alone until they are:")
}

// reportSkipped names each target that a deploy under `skip` leaves out (#1262).
//
// Parameters:
//   - `policy`: the deploy's --conflict policy; any other than `skip` says nothing.
//   - `occupied`: the occupied targets, in order.
func reportSkipped(policy op.ConflictPolicy, occupied []string) {

	if policy == op.ConflictSkip {
		reportTargets(cli.Warn, occupied,
			"%d target(s) have something in the way that isn't as writ made it (--conflict=skip): this deploy leaves it "+
				"alone, and neither places nor records them:")
	}
}

// reportStanding names each file that a failed scope no longer deploys and didn't remove.
//
// A scope that fails unwinds, so it removes nothing, and its error may not name the file. For one, writ can't archive
// anything under a Mac's `/`.
//
// Parameters:
//   - `graph`: the failed scope's graph.
func reportStanding(graph *op.Graph) {

	var standing []string
	for _, target := range removedTargets(graph) {
		if _, err := os.Lstat(target); err == nil {
			standing = append(standing, target)
		}
	}

	reportTargets(cli.Warn, standing,
		"%d file(s) writ no longer deploys are still in place, because the scope failed: fix the error and deploy again, "+
			"or delete them yourself:")
}

// reportTargets says a count line, then one line per target; no targets says nothing.
//
// Parameters:
//   - `say`: [cli.Note] or [cli.Warn].
//   - `targets`: the targets to name.
//   - `heading`: the count line's format, with one %d for the count.
func reportTargets(say func(format string, args ...any), targets []string, heading string) {

	if len(targets) == 0 {
		return
	}

	say(heading, len(targets))
	for _, target := range targets {
		say("  %s", target)
	}
}

// formatSummary renders a human-readable deployment summary from a trace's per-action tally.
//
// Parameters:
//   - `s`: the tally from [op.Trace.Summarize].
//
// Returns:
//   - `string`: the summary line (e.g. "3 files (2 links, 1 templates)").
func formatSummary(s op.Summary) string {

	byAction := s.ByAction()

	completed := func(name op.ActionName) int {
		if a, ok := byAction[string(name)]; ok {
			return a.Completed()
		}
		return 0
	}

	links := completed(file.Link)
	templates := completed(file.WriteText) + completed(file.WriteBytes)
	secrets := completed(encryption.DecryptSopsFile)
	copies := completed(file.Copy)
	totalFiles := links + templates + secrets + copies
	removed := completed(file.Remove)

	packages := completed(pkg.Install) + completed(pkg.Upgrade) + completed(pkg.Remove)

	if packages > 0 {
		result := fmt.Sprintf("%d packages", packages)
		if removed > 0 {
			result += fmt.Sprintf(", %d files removed", removed)
		}
		if s.Skipped() > 0 {
			result += fmt.Sprintf(", %d skipped", s.Skipped())
		}
		if s.Failed() > 0 {
			result += fmt.Sprintf(", %d failed", s.Failed())
		}
		return result
	}

	result := fmt.Sprintf("%d files", totalFiles)
	if links > 0 {
		result += fmt.Sprintf(" (%d links", links)
		if templates > 0 {
			result += fmt.Sprintf(", %d templates", templates)
		}
		if secrets > 0 {
			result += fmt.Sprintf(", %d secrets", secrets)
		}
		if copies > 0 {
			result += fmt.Sprintf(", %d copies", copies)
		}
		result += ")"
	}
	if removed > 0 {
		result += fmt.Sprintf(", %d removed", removed)
	}
	if s.Skipped() > 0 {
		result += fmt.Sprintf(", %d skipped", s.Skipped())
	}
	if s.Failed() > 0 {
		result += fmt.Sprintf(", %d failed", s.Failed())
	}
	return result
}
