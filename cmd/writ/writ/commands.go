// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package writ

import (
	"fmt"
	"strings"

	"github.com/NobleFactor/devlore-cli/cmd/internal/lorepackage"
	"github.com/NobleFactor/devlore-cli/pkg/xdg"

	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/decommission"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/deploy"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/layer"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/reconcile"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/upgrade"
	"github.com/spf13/cobra"

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
)

// newDeployCmd builds `writ deploy [<project>...]`.
//
// Returns:
//   - `*cobra.Command`: the assembled deploy command.
func newDeployCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deploy [flags] [<project>...]",
		Short: "Deploy projects by creating symlinks in the target location",
		Long: `Deploy projects by creating symlinks in the target location.

A bare "writ deploy" deploys the implicit set: the reserved common project and one
project per configured layer repository, named for the repository (#843, #850), plus
whatever the current record already holds. Naming a project adds it, from every
layer that carries it; a name no registered layer carries is refused.

Files inside each project directory are symlinked to the target (default: ~).
Platform-specific variants (e.g., project.Darwin) are selected automatically.
If a project contains packages-manifest.yaml, the manifest is resolved through
the lore Planner, adding package installation nodes to the execution graph.

A deploy also removes each file writ placed that it no longer plans: one whose source
left its layer, and one from a layer you unset or a segment you leave out. It archives
the file to the recovery site, and removes each directory the removal leaves empty. A
file you changed is left and reported. While a registered layer can't be read, deploy
refuses to run and names the layer.

Conflict handling (--conflict) — occupied targets (phase-8 step 49):
  stop     (default) Refuse foreign or locally-modified occupants, listing them;
           writ's own unmodified outputs are recognized and replaced, so
           redeploys flow without the flag
  skip     Leave those occupants alone, name the targets they hold, and deploy
           the rest; writ records nothing for a target it leaves
  replace  Archive each occupant to the recovery site and overwrite (restorable)`,
		Example: `  writ deploy                    # the implicit set: common and the layer repositories' projects
  writ deploy noblefactor
  writ deploy noblefactor thenobles
  writ deploy --conflict=replace noblefactor
  writ deploy --conflict=skip noblefactor
  writ deploy -s ROLE=desktop noblefactor`,
		RunE: runDeployV2,
	}

	cmd.Flags().StringP("conflict", "c", "stop", "Occupied-target policy: stop, skip, replace")
	cmd.Flags().StringArrayP("segment", "s", nil, "Set a segment's value, NAME=value (repeatable); an extra must be declared in writ.segments")
	cmd.Flags().Bool("allow-dirty", false, "Allow planning against layers with uncommitted changes")

	return cmd
}

// runDeployV2 implements the deploy command on the deploy package (phase-8 step 47 slice 1).
//
// Parsing stays here (cobra/viper are command-layer); planning and execution live in
// [deploy.Execute] — tree walk, layer pinning, per-scope graphs, store persistence, and reporting.
//
// Parameters:
//   - `cmd`: the command, its flags parsed.
//   - `args`: the projects the user named.
//
// Returns:
//   - `error`: non-nil when the configuration or the registry can't be read, or the deploy fails.
func runDeployV2(cmd *cobra.Command, args []string) error {

	cfg, err := parseDeployConfig(cmd, args)
	if err != nil {
		return err
	}

	// The selection, and how each project got in: the bare form deploys the implicit set and what the record
	// holds, and naming a project adds it (#843, #850).
	cli.Note("Projects: %s", cfg.Selection.Narration())

	// The registry answers one question at plan time, whether a manifest claim names a registry package; the
	// packages themselves plan through the pkg provider (#814).
	registryClient, err := lorepackage.NewRegistry()
	if err != nil {
		return fmt.Errorf("registry client: %w", err)
	}

	graphs, err := deploy.Execute(cmd.Context(), &deploy.Config{
		SourceRoot:   cfg.SourceRoot,
		TargetRoot:   cfg.TargetRoot,
		LayerSources: cfg.LayerSources,
		Projects:     cfg.Projects,
		Segments:     cfg.Segments,
		Vars:         cfg.TemplateData,
		Conflict:     cfg.ConflictPolicy,
		Registry:     registryClient,
		AllowDirty:   cfg.AllowDirty,
		DryRun:       cfg.DryRun,
		Verbose:      cfg.Verbose,
	})
	if err != nil {
		return err
	}

	// Under --dry-run the plan is the result, and the pipeline renders it like any other.
	if graphs != nil {
		return cli.Emit(cmd, graphs)
	}
	return nil
}

// expandPath expands ~ to $HOME in paths.
//
// Parameters:
//   - `path`: the path to expand.
//
// Returns:
//   - `string`: the path with a leading ~ expanded; any other path as it is.
func expandPath(path string) string {

	if strings.HasPrefix(path, "~/") {
		return xdg.UserHomeDir() + path[1:]
	}
	if path == "~" {
		return xdg.UserHomeDir()
	}

	return path
}

// newDecommissionCmd builds `writ decommission <project>...`.
//
// Returns:
//   - `*cobra.Command`: the assembled decommission command.
func newDecommissionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "decommission [flags] <project>...",
		Short: "Remove deployed files and clean up resources for specified projects",
		Long: `Remove deployed files and clean up resources for specified projects.

The deployed inventory comes from the store readback (never a directory scan), so
decommission removes exactly what writ's runs put into effect. Symlinked entries are
unlinked — a target the user replaced with a real file is refused, not deleted.
Copied files are removed with recovery-site archival (restorable on unwind).

Signature-gated safety (refusing unsigned state) arrives with graph signing (step 46).

`,
		Example: `  writ decommission noblefactor              # Remove project files
  writ decommission all noblefactor          # Remove multiple projects
  writ decommission --prune noblefactor      # Also remove empty parent directories`,
		Args: cobra.MinimumNArgs(1),
		RunE: runDecommission,
	}

	cmd.Flags().Bool("prune", false, "Remove empty parent directories after file removal")

	return cmd
}

// runDecommission implements the decommission command on the decommission package (phase-8 step 47 slice 2).
//
// Parameters:
//   - `cmd`: the command, its flags parsed.
//   - `args`: the projects to decommission.
//
// Returns:
//   - `error`: non-nil when the decommission fails.
func runDecommission(cmd *cobra.Command, args []string) error {

	cfg := parseDecommissionConfig(cmd, args)

	graphs, err := decommission.Execute(cmd.Context(), &decommission.Config{
		Projects: cfg.Projects,
		Prune:    cfg.Prune,
		DryRun:   cfg.DryRun,
		Verbose:  cfg.Verbose,
	})
	if err != nil {
		return err
	}

	// Under --dry-run the plan is the result, and the pipeline renders it like any other.
	if graphs != nil {
		return cli.Emit(cmd, graphs)
	}
	return nil
}

// newUpgradeCmd builds `writ upgrade [<project>...]`.
//
// Returns:
//   - `*cobra.Command`: the assembled upgrade command.
func newUpgradeCmd() *cobra.Command {

	cmd := &cobra.Command{
		Use:   "upgrade [<project>...]",
		Short: "Regenerate copied files (templates, secrets) from current sources",
		Long: `Regenerate copied files (templates, secrets) from current sources.

Symlinks are not affected. Only files that were copied during deployment
(templates expanded, secrets decrypted) are regenerated.

The copied inventory comes from the store readback; source templates/secrets are
re-processed through the same planned chains deploy uses.

Each copied file is classified first: a missing target regenerates freely; an
up-to-date target is left alone; a differing target skips with a warning and
regenerates only under --force — until recorded content identity lands (step 48),
source-changed cannot be distinguished from target-modified. Encrypted (sops)
entries cannot be compared without decrypting and follow the same --force rule.`,
		Example: `  writ upgrade                     # Regenerate all copied files
  writ upgrade noblefactor         # Regenerate for specific project
  writ upgrade --force             # Overwrite locally modified files`,
		RunE: runUpgrade,
	}

	cmd.Flags().Bool("force", false, "Overwrite locally modified files without prompting")
	cmd.Flags().StringArrayP("segment", "s", nil, "Set a segment's value, NAME=value (repeatable); an extra must be declared in writ.segments")

	return cmd
}

// runUpgrade implements the upgrade command on the upgrade package (phase-8 step 47 slice 2).
//
// Parameters:
//   - `cmd`: the command, its flags parsed.
//   - `args`: the projects to upgrade; none means every project.
//
// Returns:
//   - `error`: non-nil when the configuration can't be read, or the upgrade fails.
func runUpgrade(cmd *cobra.Command, args []string) error {

	cfg, err := parseUpgradeConfig(cmd, args)
	if err != nil {
		return err
	}

	graphs, err := upgrade.Execute(cmd.Context(), &upgrade.Config{
		Projects: cfg.Projects,
		Force:    cfg.Force,
		Segments: cfg.Segments,
		Vars:     cfg.TemplateData,
		DryRun:   cfg.DryRun,
		Verbose:  cfg.Verbose,
	})
	if err != nil {
		return err
	}

	// Under --dry-run the plan is the result, and the pipeline renders it like any other.
	if graphs != nil {
		return cli.Emit(cmd, graphs)
	}
	return nil
}

// newReconcileCmd builds `writ reconcile [<project>...]`.
//
// Returns:
//   - `*cobra.Command`: the assembled reconcile command.
func newReconcileCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reconcile [<project>...]",
		Short: "Report deployed state: what should be present, from where, and what's missing or different",
		Long: `Report deployed state: what should be present, where it should have come from, and
what's missing or different.

The report is derived from the store (the current deployment's receipts and their
graphs) — never from a directory scan — and has four sections: the registered layer
tree, the deployed inventory classified against the live filesystem, the package
operations writ's runs performed, and store health. Reconcile produces a report; each
finding names the lifecycle command that repairs it. The report is one JSON document,
rendered by --output like every other result; --jq '.entries' selects the delta alone.

Entry states -- the record is the reference:
  linked     The symlink is as recorded, its referent's content as recorded
  copied     The copied file is as recorded, its source's content as recorded
  absent     The record says a target is there and it is not      → writ deploy
  changed    The target is there but is not what the record says  → writ deploy (link), writ upgrade --force (copy)
  dangling   The source the record names does not resolve         → writ deploy
  stale      As recorded; the source resolves and its content moved → writ upgrade

Exit status -- the answer, gateable like git diff --exit-code (#756):
  0    deployed and clean: every entry is linked or copied
  1    deployed and drifted: any entry is absent, changed, dangling or stale
  66   never deployed: no current deployment to compare against`,
		Example: `  writ reconcile                 # Report everything writ has deployed
  writ reconcile noblefactor     # Report one project
  writ reconcile -o json         # Machine-readable report
  writ reconcile -o table        # Aligned columns`,
		RunE: runReconcile,
	}

	cmd.Flags().StringArrayP("segment", "s", nil, "Set a segment's value, NAME=value (repeatable); an extra must be declared in writ.segments")

	return cmd
}

// runReconcile implements the reconcile command on the reconcile package.
//
// Parameters:
//   - `cmd`: the command, its flags parsed.
//   - `args`: the projects to report; none means every project.
//
// Returns:
//   - `error`: non-nil when the configuration or the record can't be read, or an entry drifted (#756).
func runReconcile(cmd *cobra.Command, args []string) error {

	cfg, err := parseReconcileConfig(cmd, args)
	if err != nil {
		return err
	}

	report, err := reconcile.BuildReport(cmd.Context(), &reconcile.Config{
		Projects: cfg.Projects,
		Verbose:  cfg.Verbose,
		Segments: cfg.Segments,
		Vars:     cfg.TemplateData,
	})
	if err != nil {
		return err
	}

	// The report is the result. Rendering is the pipeline's, so every --output value, --jq and --filter
	// apply to it exactly as they do to any other command's result.
	if err := cli.Emit(cmd, report); err != nil {
		return err
	}

	// The exit status is the answer (#756): the report is rendered whatever it says, and drift exits 1 the way
	// `git diff --exit-code` does, so a script gates on the code and reads the report for the repair.
	if report.HasDrift() {
		return cli.ExitWith(cli.ExitError,
			fmt.Errorf("reconcile: %d of %d entries drifted; the report names the repair per entry",
				report.DriftCount(), len(report.Entries)))
	}

	return nil
}

// getConfiguredRepo returns a registered layer's working tree, or an empty string when the layer is not registered.
//
// Parameters:
//   - `name`: the layer.
//
// Returns:
//   - `string`: the working tree, as [layer.Read] reports its root; empty unless the layer is registered.
func getConfiguredRepo(name string) string {

	read := layer.Read(name)
	if read.State != layer.Registered {
		return ""
	}

	return read.Root
}
