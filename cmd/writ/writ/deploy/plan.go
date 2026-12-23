// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package deploy

import (
	"context"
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
	"github.com/NobleFactor/devlore-cli/pkg/application"
	"github.com/NobleFactor/devlore-cli/pkg/assert"
	"github.com/NobleFactor/devlore-cli/pkg/fsroot"
	"github.com/NobleFactor/devlore-cli/pkg/op"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/encryption"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/file"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/plan"
	"github.com/NobleFactor/devlore-cli/pkg/op/provider/template"
)

// PinInfo carries the layer-pinning results that ride the graphs' origin annotations.
type PinInfo struct {

	// CommitHashes maps each pinned layer to the commit hash its snapshot was taken at.
	CommitHashes map[string]string

	// DirtyLayers names the layers that had uncommitted changes at pin time (planning proceeded under
	// --allow-dirty).
	DirtyLayers []string
}

// BuildResult is the outcome of planning.
//
// One graph per populated target scope, plus the tree's collision report for command-layer presentation.
type BuildResult struct {

	// Graphs holds one assembled, immutable graph per populated target scope.
	Graphs []*op.Graph

	// Collisions are the files the tree build found in more than one selected directory, each taken from the one
	// applied later.
	Collisions []tree.Collision

	// Duplicates are the products more than one manifest claimed, with what the merge did (#814).
	Duplicates []Duplicate

	// Deferred are the claims that resolve to registry packages, noted and not planned until #877.
	Deferred []Deferred

	// Departures are the replaced record's entries whose targets the plan no longer names, each with its fate
	// (#960).
	Departures []Departure

	// Occupied are the planned targets with something in the way that writ didn't make, or that the user changed since, in
	// target order. A deploy under `stop` refuses over them, and one under `skip` leaves them out of its graphs (#1262).
	// One under `replace` archives whatever is in its way, and lists none.
	Occupied []string
}

// BuildGraphs walks the source tree and plans one immutable graph per populated target scope.
//
// Single-source mode (no layer sources) yields one unscoped graph against `cfg.TargetRoot`. Multi-source mode
// partitions the tree's winning entries by target scope ("System" / "Home") and yields one graph per populated
// scope, each against its own target root. Each graph's origin annotations carry the writ metadata bag — source
// and target roots, projects, segments, layers, the pin's commit hashes and dirty layers, the run root, and the
// per-unit file inventory (`files`) the readback package folds.
//
// The record being replaced is read against the plan (#960). A file it holds that the plan doesn't name, and that
// stands as writ made it, is removed in the graph of its recorded target root, whatever name the record gives the
// scope, before that graph's directories and links; a target root left with removals alone gets a graph of its own.
//
// The plan is read against the targets too. Under `skip`, a file with something of the user's in its way is left out,
// so no run touches what stands there and the record doesn't claim it (#1262).
//
// Parameters:
//   - `ctx`: the planning context.
//   - `cfg`: the resolved deploy configuration.
//   - `pin`: the layer-pinning results; zero-valued in single-source mode.
//   - `record`: the record this deploy replaces; empty when nothing is deployed.
//
// Returns:
//   - `*BuildResult`: the per-scope graphs, the collision report, the departures and the occupied targets.
//   - `error`: non-nil when `cfg.Registry` is nil, or when the tree build or any scope's planning fails.
func BuildGraphs(ctx context.Context, cfg *Config, pin *PinInfo, record *readback.Inventory) (*BuildResult, error) {

	if cfg.Registry == nil {
		return nil, errors.New("deploy: no registry: there is always a registry, and a nil one is a programming error")
	}

	result, err := tree.Build(tree.BuildConfig{
		SourceRoot: cfg.SourceRoot,
		TargetRoot: cfg.TargetRoot,
		Sources:    cfg.LayerSources,
		Projects:   cfg.Projects,
		Segments:   cfg.Segments,
	})
	if err != nil {
		return nil, fmt.Errorf("build tree: %w", err)
	}

	build := &BuildResult{Collisions: result.Collisions}
	build.Departures = classifyRecord(cfg.LayerSources, pin, record, result.Files)
	removals := removalsByRoot(build.Departures)

	// Single-source mode is one scope, whose name is empty.
	scopeTargetRoots := map[string]string{"": cfg.TargetRoot}
	for _, src := range cfg.LayerSources {
		scopeTargetRoots[src.TargetName] = src.TargetRoot
	}

	filesByScope := make(map[string][]*tree.FileEntry)
	for _, f := range result.Files {
		targetRoot := scopeTargetRoots[f.TargetName]
		if cfg.Conflict == op.ConflictStop && isOccupied(f.Target, removals[targetRoot], record) {
			build.Occupied = append(build.Occupied, f.Target)
		}
		if cfg.Conflict == op.ConflictSkip && isSkipped(f, targetRoot, removals[targetRoot], record) {
			build.Occupied = append(build.Occupied, f.Target)
			continue
		}
		filesByScope[f.TargetName] = append(filesByScope[f.TargetName], f)
	}
	slices.Sort(build.Occupied)

	// Manifests group by scope the same way, keeping the contribution order [tree.BuildResult.Manifests] put them
	// in (#814).
	manifestsByScope := make(map[string][]*tree.FileEntry)
	for _, m := range result.Manifests {
		manifestsByScope[m.TargetName] = append(manifestsByScope[m.TargetName], m)
	}

	scopes := slices.AppendSeq(slices.Collect(maps.Keys(filesByScope)), maps.Keys(manifestsByScope))
	slices.Sort(scopes)

	for _, scope := range slices.Compact(scopes) {
		targetRoot := scopeTargetRoots[scope]
		graph, duplicates, deferred, err := buildScopeGraph(
			ctx, cfg, pin,
			scope, targetRoot,
			scopeLayers(cfg.LayerSources, scope), filesByScope[scope], manifestsByScope[scope], removals[targetRoot],
		)
		if err != nil {
			return nil, err
		}
		build.Graphs = append(build.Graphs, graph)
		build.Duplicates = append(build.Duplicates, duplicates...)
		build.Deferred = append(build.Deferred, deferred...)
		delete(removals, targetRoot)
	}

	graphs, err := planRemovalScopes(ctx, cfg, pin, removals)
	if err != nil {
		return nil, err
	}
	build.Graphs = append(build.Graphs, graphs...)
	return build, nil
}

// PlanFileChain plans one file entry's pipeline and returns the target-producing invocation.
//
// Exported as the family's shared chain seam: upgrade re-plans copied entries through the same pipelines.
// The tree's pipelines map onto the sealed actions as: `[file.link]` → one `file.link`;
// `[encryption.decrypt, file.copy]` → one `encryption.decrypt_sops_file` (the decrypt is compound — it reads,
// decrypts, and writes 0600); `[template.render_bytes, file.copy]` → `file.read_text` → `template.render_text`
// → `file.write_text` (promise-chained); the decrypt+render pipeline decrypts to the target, then reads the
// decrypt's product, renders, and rewrites it 0600.
//
// Parameters:
//   - `provider`: the plan provider to register invocations into.
//   - `f`: the tree entry to plan.
//   - `data`: the template data map for render chains.
//
// Returns:
//   - `*op.Invocation`: the final, target-producing invocation (the readback correlates on its unit ID).
//   - `string`: the final invocation's action name.
//   - `error`: non-nil when the pipeline is unknown or a planning call fails.
func PlanFileChain(provider *plan.Provider, f *tree.FileEntry, data map[string]any) (*op.Invocation, string, error) {

	// The plan carries rels (#584 phase 2): a path under the planning environment's root renders in plan space against
	// it, and a graph of rels relocates with it.
	target, err := PlanSpacePath(provider.RuntimeEnvironment(), f.Target)
	if err != nil {
		return nil, "", err
	}
	source := ""
	if runReads(f) {
		if source, err = PlanSpacePath(provider.RuntimeEnvironment(), f.Source); err != nil {
			return nil, "", err
		}
	}

	pipeline := strings.Join(f.Operations, "+")

	switch pipeline {

	case string(file.Link):
		// The link targets the ORIGIN path: the snapshot this entry was read from is removed when the
		// run ends, so a durable link must point at the layer repo itself (ruled 2026-08-08). The run never reads the
		// origin, so one outside the root keeps its absolute path (2.4, "Confinement and Source Reachability").
		origin := f.Origin
		if rel, within := fsroot.RelWithin(provider.RuntimeEnvironment().Root().Name(), f.Origin); within {
			origin = rel
		}
		invocation, err := provider.Plan(file.Link, nil, map[string]any{
			"source_path": origin,
			"target_path": target,
		})
		return invocation, string(file.Link), err

	case "encryption.decrypt+file.copy":
		invocation, err := provider.Plan(encryption.DecryptSopsFile, nil, map[string]any{
			"source":           source,
			"destination_path": target,
		})
		return invocation, string(encryption.DecryptSopsFile), err

	case "template.render_bytes+file.copy":
		content, err := provider.Plan(file.ReadText, nil, map[string]any{"resource": source})
		if err != nil {
			return nil, "", err
		}
		rendered, err := provider.Plan(template.RenderText, nil, map[string]any{
			"content": content,
			"data":    data,
		})
		if err != nil {
			return nil, "", err
		}
		mode := f.Mode
		if mode == 0 {
			mode = 0o644
		}
		invocation, err := provider.Plan(file.WriteText, nil, map[string]any{
			"destination_path": target,
			"content":          rendered,
			"mode":             mode,
			"user":             "", "group": "",
		})
		return invocation, string(file.WriteText), err

	case "encryption.decrypt+template.render_bytes+file.copy":
		decrypted, err := provider.Plan(encryption.DecryptSopsFile, nil, map[string]any{
			"source":           source,
			"destination_path": target,
		})
		if err != nil {
			return nil, "", err
		}
		content, err := provider.Plan(file.ReadText, nil, map[string]any{"resource": decrypted})
		if err != nil {
			return nil, "", err
		}
		rendered, err := provider.Plan(template.RenderText, nil, map[string]any{
			"content": content,
			"data":    data,
		})
		if err != nil {
			return nil, "", err
		}
		invocation, err := provider.Plan(file.WriteText, nil, map[string]any{
			"destination_path": target,
			"content":          rendered,
			"mode":             os.FileMode(0o600),
			"user":             "", "group": "",
		})
		return invocation, string(file.WriteText), err

	default:
		return nil, "", fmt.Errorf("unknown pipeline %q", pipeline)
	}
}

// PlanSpacePath renders the machine-absolute `abs` in plan space: the slash-canonical rel against the
// planning environment's root.
//
// writ's planners choose a run root that holds every path the run reads or writes ([runRootFor] and the per-command
// equivalents), so a path outside the root is a planning defect, not an input case.
//
// Parameters:
//   - `runtimeEnvironment`: the planning environment; its root is the run root the rel binds to.
//   - `abs`: the machine-absolute path to render.
//
// Returns:
//   - `string`: the slash-canonical rel.
//   - `error`: non-nil when `abs` cannot be made relative to the root, or escapes it.
func PlanSpacePath(runtimeEnvironment *op.RuntimeEnvironment, abs string) (string, error) {

	root := runtimeEnvironment.Root().Name()

	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", fmt.Errorf("plan space: %q against root %q: %w", abs, root, err)
	}

	slash := filepath.ToSlash(rel)

	if slash == ".." || strings.HasPrefix(slash, "../") {
		return "", fmt.Errorf("plan space: %q escapes the run root %q — widen the root before planning", abs, root)
	}

	return slash, nil
}

// CommonAncestor returns the deepest directory containing both `a` and `b`.
//
// Parameters:
//   - `a`: the first absolute path.
//   - `b`: the second absolute path.
//
// Returns:
//   - `string`: the deepest common ancestor directory.
func CommonAncestor(a, b string) string {

	segmentsA := strings.Split(filepath.Clean(a), string(filepath.Separator))
	segmentsB := strings.Split(filepath.Clean(b), string(filepath.Separator))

	var common []string
	for i := 0; i < len(segmentsA) && i < len(segmentsB) && segmentsA[i] == segmentsB[i]; i++ {
		common = append(common, segmentsA[i])
	}

	ancestor := strings.Join(common, string(filepath.Separator))
	if ancestor == "" {
		return string(filepath.Separator)
	}
	return ancestor
}

// region HELPER FUNCTIONS

// buildScopeGraph plans one scope's graph.
//
// The graph holds the manifest-resolved package units, the removals of the files the plan no longer names, deduped
// parent mkdirs, and one planned chain per file entry, assembled under an origin carrying the writ annotation bag.
//
// Parameters:
//   - `ctx`: the planning context.
//   - `cfg`: the resolved deploy configuration.
//   - `pin`: the layer-pinning results for the annotation bag.
//   - `scope`: the target scope ("System" / "Home"), or "" in single-source mode.
//   - `targetRoot`: the scope's target root.
//   - `layers`: the layer names contributing to this scope, in source order.
//   - `files`: the tree entries for this scope.
//   - `manifests`: the scope's package manifests.
//   - `removals`: the scope's recorded entries to remove (#960).
//
// Returns:
//   - `*op.Graph`: the assembled scope graph.
//   - `[]Duplicate`: the products more than one of the scope's manifests claimed.
//   - `[]Deferred`: the scope's claims that resolve to registry packages.
//   - `error`: non-nil when planning or assembly fails.
func buildScopeGraph(
	ctx context.Context, cfg *Config, pin *PinInfo,
	scope, targetRoot string, layers []string, files, manifests []*tree.FileEntry, removals []readback.Entry,
) (*op.Graph, []Duplicate, []Deferred, error) {

	runRoot := runRootFor(targetRoot, files)

	spec := deploySpec(runRoot, cfg.DryRun)

	var (
		duplicates []Duplicate
		deferred   []Deferred
	)

	graph, err := op.Plan(ctx, spec, func(environment *op.RuntimeEnvironment) (*op.Graph, error) {

		provider := plan.NewProvider(environment)

		packages, scopeDuplicates, scopeDeferred, err := planManifests(cfg, provider, environment, scope, manifests)
		if err != nil {
			return nil, err
		}
		duplicates, deferred = scopeDuplicates, scopeDeferred

		var units []op.ExecutableUnit
		if packages != nil {
			units = append(units, packages)
		}

		// The removals register before the directories and links, and registration order is execution order: a link
		// gives way to a directory of the same name (#960).
		fileMetas := make(map[string]any, len(removals)+len(files))
		for i := range removals {
			if err := planRemoval(provider, &removals[i], pruneBoundary(&removals[i], files), fileMetas); err != nil {
				return nil, err
			}
		}

		if err := planDirectories(provider, parentDirectories(cfg.Conflict, files, removals)); err != nil {
			return nil, err
		}

		if err := planChains(provider, files, templateData(cfg), fileMetas); err != nil {
			return nil, err
		}

		units = append(units, parentlessUnits(provider)...)

		origin := op.NewOriginBase("writ", scope, op.NewAnnotationMap(map[string]any{
			"source_root":   cfg.SourceRoot,
			"target_root":   targetRoot,
			"run_root":      runRoot,
			"projects":      cfg.Projects,
			"segments":      segmentMap(cfg.Segments),
			"layers":        layers,
			"commit_hashes": pin.CommitHashes,
			"dirty_layers":  pin.DirtyLayers,
			"files":         fileMetas,
		}))

		// The catalog travels with the graph (§5.4): the planning session interned this graph's claims
		// into the environment's catalog — a fresh one here would strand them (the empty-section defect
		// scoped verification exposed, 2026-08-22).
		graph, err := op.NewGraph(op.NewGraphSpec().WithOrigin(origin).WithUnits(units...).
			WithResourceCatalog(environment.ResourceCatalog).
			WithTimestamp(environment.ConceivedAt))
		if err != nil {
			return nil, fmt.Errorf("assemble scope %q: %w", scope, err)
		}
		return graph, nil
	})

	return graph, duplicates, deferred, err
}

// parentDirectories lists the directories that files go into, each once, in path order.
//
// Under `skip`, it leaves out a directory that the user linked elsewhere, unless the graph removes the link first. The
// run would archive the link and make a directory in its place (#822), and it can place the file through the link
// (#1262).
//
// Parameters:
//   - `policy`: the deploy's --conflict policy.
//   - `files`: the scope's tree entries.
//   - `removals`: the entries whose files the scope's graph removes.
//
// Returns:
//   - `[]string`: the directories to make.
func parentDirectories(policy op.ConflictPolicy, files []*tree.FileEntry, removals []readback.Entry) []string {

	directories := make([]string, 0, len(files))
	for _, f := range files {
		directories = append(directories, filepath.Dir(f.Target))
	}
	slices.Sort(directories)
	directories = slices.Compact(directories)

	if policy != op.ConflictSkip {
		return directories
	}

	return slices.DeleteFunc(directories, func(directory string) bool {
		info, err := os.Lstat(directory)
		return err == nil && !info.IsDir() &&
			!slices.ContainsFunc(removals, func(entry readback.Entry) bool { return entry.Target == directory })
	})
}

// planDirectories plans one `file.mkdir` per directory.
//
// The write-family actions do not create parent directories; the mkdirs plan first (registration order is
// execution order) and are idempotent over existing directories.
//
// Parameters:
//   - `provider`: the plan provider to register invocations into.
//   - `directories`: the directories to make.
//
// Returns:
//   - `error`: non-nil when a mkdir cannot be planned.
func planDirectories(provider *plan.Provider, directories []string) error {

	for _, directory := range directories {
		if _, err := provider.Plan(file.Mkdir, nil, map[string]any{
			"path": directory,
			"mode": os.FileMode(0o755),
			"user": "", "group": "",
		}); err != nil {
			return fmt.Errorf("plan mkdir %s: %w", directory, err)
		}
	}

	return nil
}

// parentlessUnits drains the provider's registered, still-parentless invocation targets as executable units.
//
// Manifest planning wraps its own invocations into phase subgraphs (parenting them); what remains parentless
// is exactly the file chains this package planned.
//
// Parameters:
//   - `provider`: the plan provider whose invocation registry to drain.
//
// Returns:
//   - `[]op.ExecutableUnit`: the parentless units in registration order.
func parentlessUnits(provider *plan.Provider) []op.ExecutableUnit {

	var units []op.ExecutableUnit
	for _, invocation := range provider.InvocationRegistry().All() {
		if invocation.Target.ParentID() == "" {
			units = append(units, invocation.Target)
		}
	}
	return units
}

// deploySpec constructs a fresh [op.RuntimeEnvironmentSpec] anchored at `root` for one phase of a deploy
// (planning or execution — each phase's environment mints its own Root from the anchor and closes it; the
// spec carries no live handle, issue #393).
//
// At the file provider's write seam, a run replaces whatever stands at a target it writes, under every --conflict
// policy (phase-8 step 49). By then the policy has decided: pre-flight refused over the occupied targets, or the plan
// left them out, or the user asked to replace what they hold. A run that skipped a target would record a file writ
// didn't place (#1262).
//
// Parameters:
//   - `root`: the absolute path the confined Root is anchored at.
//   - `dryRun`: forwarded to the application flag map for the framework's dry-run readers.
//
// Returns:
//   - `*op.RuntimeEnvironmentSpec`: the constructed spec.
func deploySpec(root string, dryRun bool) *op.RuntimeEnvironmentSpec {

	return op.NewRuntimeEnvironmentSpec("writ").
		WithStatus(cli.UI()).
		WithRoot(root).
		WithApplication(&application.Application{
			Name:  "writ",
			Flags: map[string]any{"dry-run": dryRun, "conflict": op.ConflictReplace},
		})
}

// runSpec constructs the execution spec for a planned scope graph, anchored at the run root recorded in the
// graph's origin annotations.
//
// Parameters:
//   - `graph`: the scope graph; its origin annotations carry `run_root`.
//   - `dryRun`: forwarded to the application flag map.
//
// Returns:
//   - `*op.RuntimeEnvironmentSpec`: the constructed spec.
//   - `error`: non-nil when the run root is missing from the annotations.
func runSpec(graph *op.Graph, dryRun bool) (*op.RuntimeEnvironmentSpec, error) {

	value, ok := graph.Origin().Annotations().Get("run_root")
	root := ""
	if ok {
		root = assert.Type[string]("run_root annotation", value)
	}
	if !ok || root == "" {
		return nil, fmt.Errorf("graph %s carries no run_root annotation", graph.Checksum())
	}

	return deploySpec(root, dryRun), nil
}

// planChains plans every file chain and collects the per-target file metadata for the graph origin.
//
// Parameters:
//   - `provider`: the scope's plan provider.
//   - `chains`: the file-chain entries.
//   - `data`: the template render data.
//   - `fileMetas`: the per-target metadata, keyed by the final invocation's target ID; each chain adds its own.
//
// Returns:
//   - `error`: non-nil when any chain fails to plan.
func planChains(provider *plan.Provider, chains []*tree.FileEntry, data, fileMetas map[string]any) error {

	for _, f := range chains {
		finalInvocation, action, err := PlanFileChain(provider, f, data)
		if err != nil {
			return fmt.Errorf("plan %s: %w", f.ID, err)
		}
		// `source` is the origin path a durable record names; `read_from` is the path the run read -- the pinned
		// snapshot under a layered deploy -- and the path the ledger records the source's content identity under,
		// so readback can join the origin to its recorded digest (#923).
		fileMetas[finalInvocation.Target.ID()] = map[string]any{
			"target":    f.Target,
			"source":    f.Origin,
			"read_from": f.Source,
			"project":   f.Project,
			"layer":     f.Layer,
			"action":    action,
		}
	}

	return nil
}

// planRemovalScopes plans a graph of removals alone for each target root with files to remove and nothing to deploy.
//
// The last file of such a root's scope left (#960). Each graph is confined to its root, and takes the scope name of its
// first entry.
//
// Parameters:
//   - `ctx`: the planning context.
//   - `cfg`: the resolved deploy configuration.
//   - `pin`: the layer-pinning results for the annotation bag.
//   - `removals`: the entries to remove, by target root; the roots that got a graph with files are gone.
//
// Returns:
//   - `[]*op.Graph`: one graph per target root, in root order.
//   - `error`: non-nil when any graph's planning fails.
func planRemovalScopes(
	ctx context.Context, cfg *Config, pin *PinInfo, removals map[string][]readback.Entry,
) ([]*op.Graph, error) {

	var graphs []*op.Graph
	for _, targetRoot := range slices.Sorted(maps.Keys(removals)) {
		entries := removals[targetRoot]
		graph, _, _, err := buildScopeGraph(ctx, cfg, pin, entries[0].Scope, targetRoot, nil, nil, nil, entries)
		if err != nil {
			return nil, err
		}
		graphs = append(graphs, graph)
	}
	return graphs, nil
}

// runReads reports whether a run reads an entry's source.
//
// It renders a template and decrypts a secret from the source. A link stores its origin's name, and reads nothing.
//
// Parameters:
//   - `f`: the tree entry.
//
// Returns:
//   - `bool`: true for every pipeline but a link's.
func runReads(f *tree.FileEntry) bool {
	return !slices.Equal(f.Operations, []string{string(file.Link)})
}

// runRootFor returns the root that one scope's run is confined to: the scope's target root.
//
// The run writes there, and archives there what it removes or replaces, so its recovery site is on the target's side
// (2.4, 4.5 §5). A layer may lie anywhere, because the run reads no link's origin. It renders and decrypts from a
// layer's snapshot, which is in writ's cache. A cache outside the target root widens the root to hold it, until the
// snapshots move (#846) and a run can name more than one root (#597).
//
// Parameters:
//   - `targetRoot`: the scope's target root.
//   - `files`: the scope's tree entries.
//
// Returns:
//   - `string`: the target root, or the deepest directory that also holds each source the run reads.
func runRootFor(targetRoot string, files []*tree.FileEntry) string {

	root := filepath.Clean(targetRoot)
	for _, f := range files {
		if runReads(f) {
			root = CommonAncestor(root, filepath.Dir(f.Source))
		}
	}
	return root
}

// scopeLayers returns the unique layer names contributing to `scope`, in source order (base → team → personal).
//
// Parameters:
//   - `sources`: all layer sources to filter.
//   - `scope`: the target scope name to filter by (e.g. "System", "Home").
//
// Returns:
//   - `[]string`: the unique layer names in source order; empty when no source targets `scope`.
func scopeLayers(sources []tree.LayerSource, scope string) []string {

	seen := make(map[string]bool)
	var layers []string
	for _, src := range sources {
		if src.TargetName == scope && !seen[src.Layer] {
			seen[src.Layer] = true
			layers = append(layers, src.Layer)
		}
	}
	return layers
}

// endregion
