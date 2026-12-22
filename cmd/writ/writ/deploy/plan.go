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
	"sort"
	"strings"

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/readback"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/tree"
	"github.com/NobleFactor/devlore-cli/pkg/application"
	"github.com/NobleFactor/devlore-cli/pkg/assert"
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

	// Carried are the replaced record's entries whose files stand as writ made them, and those from a directory this
	// deploy doesn't read: the record the new lifetime starts from.
	Carried []cli.RecordEntry
}

// BuildGraphs walks the source tree and plans one immutable graph per populated target scope.
//
// Single-source mode (no layer sources) yields one unscoped graph against `cfg.TargetRoot`. Multi-source mode
// partitions the tree's winning entries by target scope ("System" / "Home") and yields one graph per populated
// scope, each against its own target root. Each graph's origin annotations carry the writ metadata bag — source
// and target roots, projects, segments, layers, the pin's commit hashes and dirty layers, the run root, and the
// per-unit file inventory (`files`) the readback package folds.
//
// The record being replaced is read against the plan (#960). A file it holds from a directory this deploy reads, that
// the plan no longer names and that stands as writ made it, is removed in its scope's graph, before that scope's
// directories and links; a scope left with removals alone gets a graph of its own.
//
// Parameters:
//   - `ctx`: the planning context.
//   - `cfg`: the resolved deploy configuration.
//   - `pin`: the layer-pinning results; zero-valued in single-source mode.
//   - `record`: the record this deploy replaces; nil when nothing is deployed.
//
// Returns:
//   - `*BuildResult`: the per-scope graphs, the collision report, the departures and the carried entries.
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
	build.Departures, build.Carried = classifyRecord(cfg, pin, record, result.Files)
	removals := removalsByScope(build.Departures)

	if len(cfg.LayerSources) == 0 {
		if len(result.Files) > 0 || len(result.Manifests) > 0 || len(removals[""]) > 0 {
			graph, duplicates, deferred, err := buildScopeGraph(
				ctx, cfg, pin, "", cfg.TargetRoot, nil, result.Files, result.Manifests, removals[""])
			if err != nil {
				return nil, err
			}
			build.Graphs = append(build.Graphs, graph)
			build.Duplicates, build.Deferred = duplicates, deferred
		}
		delete(removals, "")
		graphs, err := planRemovalScopes(ctx, cfg, pin, removals)
		if err != nil {
			return nil, err
		}
		build.Graphs = append(build.Graphs, graphs...)
		return build, nil
	}

	filesByScope := make(map[string][]*tree.FileEntry)
	for _, f := range result.Files {
		filesByScope[f.TargetName] = append(filesByScope[f.TargetName], f)
	}

	// Manifests group by scope the same way, keeping the contribution order [tree.BuildResult.Manifests] put them
	// in (#814).
	manifestsByScope := make(map[string][]*tree.FileEntry)
	for _, m := range result.Manifests {
		manifestsByScope[m.TargetName] = append(manifestsByScope[m.TargetName], m)
	}

	scopeTargetRoots := make(map[string]string)
	for _, src := range cfg.LayerSources {
		scopeTargetRoots[src.TargetName] = src.TargetRoot
	}

	scopes := slices.AppendSeq(slices.Collect(maps.Keys(filesByScope)), maps.Keys(manifestsByScope))
	slices.Sort(scopes)

	for _, scope := range slices.Compact(scopes) {
		lowered := strings.ToLower(scope)
		graph, duplicates, deferred, err := buildScopeGraph(
			ctx, cfg, pin,
			lowered, scopeTargetRoots[scope],
			scopeLayers(cfg.LayerSources, scope), filesByScope[scope], manifestsByScope[scope], removals[lowered],
		)
		if err != nil {
			return nil, err
		}
		build.Graphs = append(build.Graphs, graph)
		build.Duplicates = append(build.Duplicates, duplicates...)
		build.Deferred = append(build.Deferred, deferred...)
		delete(removals, lowered)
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

	// The plan carries rels (#584 phase 2): every path the chain authors renders in plan space against the
	// planning environment's root — writ chose that root (the common ancestor of sources and targets), and
	// a graph of rels relocates with it. The origin is converted only when the entry carries one.
	source, err := PlanSpacePath(provider.RuntimeEnvironment(), f.Source)
	if err != nil {
		return nil, "", err
	}
	target, err := PlanSpacePath(provider.RuntimeEnvironment(), f.Target)
	if err != nil {
		return nil, "", err
	}
	origin := ""
	if f.Origin != "" {
		if origin, err = PlanSpacePath(provider.RuntimeEnvironment(), f.Origin); err != nil {
			return nil, "", err
		}
	}

	pipeline := strings.Join(f.Operations, "+")

	switch pipeline {

	case "file.link":
		// The link targets the ORIGIN path: the snapshot this entry was read from is removed when the
		// run ends, so a durable link must point at the layer repo itself (ruled 2026-08-08).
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
// writ's planners choose their run root as the common ancestor of every involved path ([runRootFor] and the
// per-command equivalents), so a path outside the root is a planning defect, not an input case.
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
//   - `scope`: the lowercased target scope ("system" / "home"), or "" in single-source mode.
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

	runRoot := runRootFor(cfg, targetRoot, files, removals)

	spec := deploySpec(runRoot, cfg.DryRun, cfg.Conflict)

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

		if err := planParentDirectories(provider, files); err != nil {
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

// planParentDirectories plans one deduplicated `file.mkdir` per distinct target parent directory.
//
// The write-family actions do not create parent directories; the mkdirs plan first (registration order is
// execution order) and are idempotent over existing directories.
//
// Parameters:
//   - `provider`: the plan provider to register invocations into.
//   - `files`: the scope's tree entries.
//
// Returns:
//   - `error`: non-nil when a mkdir cannot be planned.
func planParentDirectories(provider *plan.Provider, files []*tree.FileEntry) error {

	seen := make(map[string]bool)
	var directories []string

	for _, f := range files {
		directory := filepath.Dir(f.Target)
		if !seen[directory] {
			seen[directory] = true
			directories = append(directories, directory)
		}
	}

	sort.Strings(directories)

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
// Parameters:
//   - `root`: the absolute path the confined Root is anchored at.
//   - `dryRun`: forwarded to the application flag map for the framework's dry-run readers.
//   - `conflict`: the write-seam conflict policy, forwarded on the interim flag channel (phase-8 step 49).
//
// Returns:
//   - `*op.RuntimeEnvironmentSpec`: the constructed spec.
func deploySpec(root string, dryRun bool, conflict op.ConflictPolicy) *op.RuntimeEnvironmentSpec {

	return op.NewRuntimeEnvironmentSpec("writ").
		WithStatus(cli.UI()).
		WithRoot(root).
		WithApplication(&application.Application{
			Name:  "writ",
			Flags: map[string]any{"dry-run": dryRun, "conflict": conflict},
		})
}

// runSpec constructs the execution spec for a planned scope graph, anchored at the run root recorded in the
// graph's origin annotations.
//
// Parameters:
//   - `graph`: the scope graph; its origin annotations carry `run_root`.
//   - `dryRun`: forwarded to the application flag map.
//   - `conflict`: the write-seam conflict policy the pre-flight resolved for this run.
//
// Returns:
//   - `*op.RuntimeEnvironmentSpec`: the constructed spec.
//   - `error`: non-nil when the run root is missing from the annotations.
func runSpec(graph *op.Graph, dryRun bool, conflict op.ConflictPolicy) (*op.RuntimeEnvironmentSpec, error) {

	value, ok := graph.Origin().Annotations().Get("run_root")
	root := ""
	if ok {
		root = assert.Type[string]("run_root annotation", value)
	}
	if !ok || root == "" {
		return nil, fmt.Errorf("graph %s carries no run_root annotation", graph.Checksum())
	}

	return deploySpec(root, dryRun, conflict), nil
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

// planRemovalScopes plans a graph of removals alone for each scope that has files to remove and nothing to deploy.
//
// Such a scope's last file left (#960). Each graph is confined to its entries' recorded target root.
//
// Parameters:
//   - `ctx`: the planning context.
//   - `cfg`: the resolved deploy configuration.
//   - `pin`: the layer-pinning results for the annotation bag.
//   - `removals`: the entries to remove, by lowercased scope; the scopes that got a graph with files are gone.
//
// Returns:
//   - `[]*op.Graph`: one graph per scope, in scope order.
//   - `error`: non-nil when any scope's planning fails.
func planRemovalScopes(
	ctx context.Context, cfg *Config, pin *PinInfo, removals map[string][]readback.Entry,
) ([]*op.Graph, error) {

	var graphs []*op.Graph
	for _, scope := range slices.Sorted(maps.Keys(removals)) {
		entries := removals[scope]
		graph, _, _, err := buildScopeGraph(ctx, cfg, pin, scope, entries[0].TargetRoot, nil, nil, nil, entries)
		if err != nil {
			return nil, err
		}
		graphs = append(graphs, graph)
	}
	return graphs, nil
}

// runRootFor computes the confinement root for one scope.
//
// It is the deepest common ancestor of the scope's target root, every entry's source, and every removal's recorded
// target root. The run reads sources, writes targets, and removes and prunes up to a recorded root, so the root must
// span them all: typically $HOME, degrading toward "/" only when the trees genuinely span that far.
//
// Parameters:
//   - `cfg`: the deploy configuration (single-source fallback root).
//   - `targetRoot`: the scope's target root.
//   - `files`: the scope's tree entries.
//   - `removals`: the scope's recorded entries to remove.
//
// Returns:
//   - `string`: the deepest directory containing the target root, every source and every removal's target root.
func runRootFor(cfg *Config, targetRoot string, files []*tree.FileEntry, removals []readback.Entry) string {

	root := filepath.Clean(targetRoot)

	if len(cfg.LayerSources) == 0 && cfg.SourceRoot != "" {
		root = CommonAncestor(root, filepath.Clean(cfg.SourceRoot))
	}
	for _, f := range files {
		root = CommonAncestor(root, filepath.Dir(f.Source))
		// Links stat and target the origin path, so the root must span it too (ruled 2026-08-08).
		if f.Origin != "" && f.Origin != f.Source {
			root = CommonAncestor(root, filepath.Dir(f.Origin))
		}
	}
	for i := range removals {
		root = CommonAncestor(root, removals[i].TargetRoot)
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
