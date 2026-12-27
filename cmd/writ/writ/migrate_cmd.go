// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package writ

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
	"github.com/NobleFactor/devlore-cli/cmd/internal/console"
	"github.com/NobleFactor/devlore-cli/cmd/internal/devlore"
	"github.com/NobleFactor/devlore-cli/cmd/internal/lorepackage"
	"github.com/NobleFactor/devlore-cli/cmd/internal/model"
	"github.com/NobleFactor/devlore-cli/cmd/writ/writ/migrate"
	"github.com/NobleFactor/devlore-cli/internal/registry"
)

func newMigrateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "migrate [flags] <source-directory>",
		Short: "Migrate an existing environment to a writ layer",
		Long: `Migrate an existing environment repository to a writ layer.

Writ auto-detects the source system (Tuckr, Stow, chezmoi, yadm, bare git,
or script-based setups) and uses AI to analyze and restructure content to
writ conventions (Home/, System/, projects).

AI-assisted migration provides:
  - Intelligent file classification (configs, scripts, secrets)
  - Content-aware secret detection (unencrypted credentials, API keys)
  - PkgPath manifest generation from setup scripts
  - Recommendations (e.g., migrating from git-crypt to SOPS)
  - Structure validation for already writ-compatible layouts

After analysis and any restructuring, the source is registered as a layer:
  --link (default): Layer directory becomes a symlink to source location
  --move: Content is moved into the layer directory, source is deleted

Use --dry-run to preview without making changes.`,
		Example: `  # Migrate and link to source location (default)
  writ migrate ~/my-environment

  # Preview without making changes
  writ migrate --dry-run ~/my-environment

  # Move content to layer directory instead of linking
  writ migrate --move ~/my-environment

  # Migrate as team layer instead of personal
  writ migrate --layer team ~/team-environment`,
		Args: cobra.ExactArgs(1),
		RunE: runMigrate,
	}

	cmd.Flags().Bool("link", true, "Create symlink from layer to source (default)")
	cmd.Flags().Bool("move", false, "Move content to layer directory, delete source")
	cmd.Flags().String("layer", "personal", "Target layer: personal, team, or base")
	cmd.Flags().String("system", "", "Override auto-detection with a specific source system")
	cmd.Flags().Bool("non-interactive", false, "Migrate without interactive prompts")
	cmd.Flags().Int("tree-depth", 0, "Max directory depth to scan (default: 10, use lower values for smaller context)")
	cmd.Flags().Int("script-budget", 0, "Max bytes of script content to include (default: 500KB, use lower values for smaller context)")
	cmd.MarkFlagsMutuallyExclusive("link", "move")

	return cmd
}

func runMigrate(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	sourceRoot, err := filepath.Abs(args[0])
	if err != nil {
		return fmt.Errorf("resolve path: %w", err)
	}

	info, err := os.Stat(sourceRoot)
	if err != nil {
		return fmt.Errorf("source root: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("source root %s is not a directory", sourceRoot)
	}

	dryRun, _ := cmd.Root().Flags().GetBool("dry-run")          //nolint:errcheck // flag registered above
	nonInteractive, _ := cmd.Flags().GetBool("non-interactive") //nolint:errcheck // flag registered above
	useMove, _ := cmd.Flags().GetBool("move")                   //nolint:errcheck // flag registered above
	layer, _ := cmd.Flags().GetString("layer")                  //nolint:errcheck // flag registered above
	verbose, _ := cmd.Root().Flags().GetBool("verbose")         //nolint:errcheck // flag registered above
	treeDepth, _ := cmd.Flags().GetInt("tree-depth")            //nolint:errcheck // flag registered above
	scriptBudget, _ := cmd.Flags().GetInt("script-budget")      //nolint:errcheck // flag registered above

	// Validate layer
	if layer != "personal" && layer != "team" && layer != "base" {
		return fmt.Errorf("invalid --layer %q: must be personal, team, or base", layer)
	}

	// All structures go through AI for analysis, validation, and secret detection
	regClient, err := lorepackage.NewRegistry()
	if err != nil {
		return fmt.Errorf("initializing registry: %w", err)
	}

	if !regClient.Exists() {
		cli.Note("Syncing lorepackage...")
		if _, err := regClient.Sync(ctx, registry.SyncOptions{}); err != nil {
			return fmt.Errorf("registry sync failed: %w", err)
		}
	}

	// Read model flags from root command
	modelFlags := model.CLIFlags{
		Model:    mustGetString(cmd.Root(), "model"),
		APIKey:   mustGetString(cmd.Root(), "model-api-key"),
		Endpoint: mustGetString(cmd.Root(), "model-endpoint"),
		Provider: mustGetString(cmd.Root(), "model-provider"),
	}

	interactive := isInteractive(nonInteractive)
	provider, err := model.EnsureProvider(ctx, interactive, modelFlags)
	if err != nil {
		return fmt.Errorf("model provider required: %w", err)
	}
	if provider == nil {
		return fmt.Errorf("model provider required for migration analysis; configure with 'lore config model'")
	}

	opts := migrate.Options{
		SourceRoot:   sourceRoot,
		Execute:      !dryRun,
		Verbose:      verbose,
		Emit:         func(value any) error { return cli.Emit(cmd, value) },
		Provider:     provider,
		RegClient:    regClient,
		TreeDepth:    treeDepth,
		ScriptBudget: scriptBudget,
	}

	if interactive {
		return runMigrateInteractive(opts, layer, useMove, verbose)
	}

	return runMigrateBatch(ctx, opts, layer, useMove, verbose, dryRun)
}

// isInteractive returns true if the session should be interactive.
//
// Parameters:
//   - `nonInteractive`: whether the user gave --non-interactive.
//
// Returns:
//   - `bool`: false if --non-interactive was specified or stdout is not a TTY.
func isInteractive(nonInteractive bool) bool {
	if nonInteractive {
		return false
	}
	fi, err := os.Stdout.Stat() //nolint:forbidigo // asks about stdout, and writes nothing
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// runMigrateInteractive runs migration with step-by-step user confirmation.
func runMigrateInteractive(opts migrate.Options, layer string, useMove, verbose bool) error {
	session := migrate.NewSessionWithProvider(opts, opts.Provider, opts.RegClient)
	con := console.New()

	result, err := con.Run(session)
	if err != nil {
		return err
	}

	sessionResult, ok := result.(*migrate.SessionResult)
	if !ok || sessionResult == nil {
		return fmt.Errorf("migration canceled")
	}

	if !sessionResult.Executed {
		cli.Note("Migration plan exported (dry run)")
		return nil
	}

	// register layer via link or move
	layerDir := filepath.Join(devlore.WritLayersDir(), layer)

	if err := migrate.RegisterLayer(context.Background(), opts.SourceRoot, layerDir, useMove, verbose); err != nil {
		return fmt.Errorf("register layer: %w", err)
	}
	if useMove {
		cli.Success("Moved %s to %s layer", opts.SourceRoot, layer)
	} else {
		cli.Success("Linked %s layer to %s", layer, opts.SourceRoot)
	}

	return nil
}

// runMigrateBatch runs migration without interactive prompts (for CI/automation).
func runMigrateBatch(ctx context.Context, opts migrate.Options, layer string, useMove, verbose, dryRun bool) error {
	graph, analysis, err := migrate.BuildMigration(ctx, opts)
	if err != nil {
		return err
	}

	// Under --dry-run the plan is the result, and the pipeline renders it like any other.
	if dryRun {
		return opts.Emit(migrate.NewMigrationView(graph, analysis))
	}

	// Restructure content to writ conventions; persist the run's trace as the receipt even when the run
	// failed, so a failed run's journal survives (the compensation-failure contract's R4 -- the client owns
	// persistence).
	trace, execErr := migrate.Execute(ctx, graph, analysis)
	if trace != nil {
		if receiptPath, writeErr := cli.WriteTrace(trace); writeErr != nil {
			cli.Note("Failed to save receipt: %v", writeErr)
		} else if verbose {
			cli.Note("Receipt saved to %s", receiptPath)
		}
	}
	if execErr != nil {
		return execErr
	}

	// register layer via link or move
	layerDir := filepath.Join(devlore.WritLayersDir(), layer)

	if err := migrate.RegisterLayer(ctx, opts.SourceRoot, layerDir, useMove, verbose); err != nil {
		return fmt.Errorf("register layer: %w", err)
	}
	if useMove {
		cli.Success("Moved %s to %s layer", opts.SourceRoot, layer)
	} else {
		cli.Success("Linked %s layer to %s", layer, opts.SourceRoot)
	}

	return nil
}

// mustGetString gets a string flag value, returning empty string on error.
func mustGetString(cmd *cobra.Command, name string) string {
	val, _ := cmd.Flags().GetString(name) //nolint:errcheck // flag registered above
	return val
}
