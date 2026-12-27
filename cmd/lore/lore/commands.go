// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package lore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/NobleFactor/devlore-cli/cmd/internal/cli"
	"github.com/NobleFactor/devlore-cli/cmd/internal/config"
	"github.com/NobleFactor/devlore-cli/cmd/internal/lorepackage"
	"github.com/NobleFactor/devlore-cli/cmd/internal/model"
	"github.com/NobleFactor/devlore-cli/cmd/lore/lore/onboard"
	"github.com/NobleFactor/devlore-cli/internal/manifest"
	"github.com/NobleFactor/devlore-cli/internal/registry"
	"github.com/NobleFactor/devlore-cli/pkg/application"
	"github.com/NobleFactor/devlore-cli/pkg/op"
)

func newDeployCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deploy [flags] <package>... | @<manifest>",
		Short: "Deploy packages to the local system",
		Long: `Deploy packages to the local system.

This is the primary command for installing software. Lore resolves how to
install each package on your platform, then executes the four-phase pipeline:
prepare → install → provision → verify.

Packages can be specified directly or via manifest files (prefixed with @).`,
		Example: `  lore deploy kubectl gh docker
  lore deploy docker --with rootless
  lore deploy @team.manifest
  lore deploy @base.manifest @team.manifest neovim --with lsp`,
		Args: cobra.MinimumNArgs(1),
		RunE: runDeploy,
	}

	cmd.Flags().Bool("known-only", false, "Skip LOW CONFIDENCE items")
	cmd.Flags().Bool("force", false, "Proceed with LOW CONFIDENCE items without prompting")
	cmd.Flags().StringArray("with", nil, "Enable feature (can be repeated)")
	cmd.Flags().Int("parallel", 1, "Install n packages concurrently")

	return cmd
}

// resolvedPackage holds a package with its resolution confidence and features.
type resolvedPackage struct {
	pkg        *lorepackage.Release
	confidence lorepackage.Confidence
	features   []string
}

func runDeploy(cmd *cobra.Command, args []string) error {
	// 1. Parse config
	cfg, err := parseLoreDeployConfig(cmd, args)
	if err != nil {
		return err
	}

	// 2. Resolve packages and check confidence
	resolved, err := resolvePackages(cfg)
	if err != nil {
		return err
	}

	// 3. Handle low confidence packages
	resolved, err = filterLowConfidence(resolved, cfg)
	if err != nil {
		return err
	}

	if len(resolved) == 0 {
		return fmt.Errorf("no packages to deploy")
	}

	// 4. Execute deployments
	return executeDeployments(cmd.Context(), resolved, cfg)
}

// parseLoreDeployConfig parses flags and arguments into a deploy config.
func parseLoreDeployConfig(cmd *cobra.Command, args []string) (*loreDeployConfig, error) { //nolint:unparam // reserved
	features, _ := cmd.Flags().GetStringArray("with") //nolint:errcheck // flag registered by AddCommand
	knownOnly, _ := cmd.Flags().GetBool("known-only") //nolint:errcheck // flag registered by AddCommand
	force, _ := cmd.Flags().GetBool("force")          //nolint:errcheck // flag registered by AddCommand
	parallel, _ := cmd.Flags().GetInt("parallel")     //nolint:errcheck // flag registered by AddCommand

	cfg := &loreDeployConfig{
		GlobalFeatures: features,
		DryRun:         viper.GetBool("lore.dry-run"),
		Verbose:        viper.GetBool("lore.verbose"),
		KnownOnly:      knownOnly,
		Force:          force,
		Parallel:       parallel,
	}

	// Parse args into package requests
	for _, arg := range args {
		if arg != "" && arg[0] == '@' {
			// Manifest file - use shared manifest package
			m, err := manifest.Load(arg[1:])
			if err != nil {
				cli.Error("Error reading manifest %q: %v", arg[1:], err)
				continue
			}
			cli.Note("Loaded %d packages from %s", len(m.Packages), arg[1:])
			for _, entry := range m.Packages {
				cfg.Packages = append(cfg.Packages, packageRequest{
					Name:     entry.Name,
					Features: entry.With,
				})
			}
		} else {
			// Direct package name
			cfg.Packages = append(cfg.Packages, packageRequest{Name: arg})
		}
	}

	return cfg, nil
}

// loreDeployConfig holds parsed configuration for lore deploy.
type loreDeployConfig struct {
	Packages       []packageRequest
	GlobalFeatures []string
	DryRun         bool
	Verbose        bool
	KnownOnly      bool
	Force          bool
	Parallel       int
}

// packageRequest represents a package to deploy with its features.
type packageRequest struct {
	Name     string
	Features []string
}

// resolvePackages resolves all packages and reports their confidence.
func resolvePackages(cfg *loreDeployConfig) ([]resolvedPackage, error) {
	regClient, err := lorepackage.NewRegistry()
	if err != nil {
		return nil, fmt.Errorf("creating registry client: %w", err)
	}

	// Narration: progress during a mutating command whose result is its exit, so every line is stderr.
	cli.Note("Resolving packages...")
	cli.Note("%-30s %-10s %-8s %s", "PACKAGE", "SOURCE", "CONF", "STATUS")
	cli.Note("%s", strings.Repeat("-", 70))

	var resolved []resolvedPackage
	for _, req := range cfg.Packages {
		pkg, confidence, err := regClient.ResolveWithConfidence(req.Name)
		if err != nil {
			cli.Error("Error resolving package %q: %v", req.Name, err)
			continue
		}

		status := "ready"
		if confidence == lorepackage.ConfidenceLow {
			status = "unverified"
		}

		featStr := ""
		if len(req.Features) > 0 {
			featStr = " [" + strings.Join(req.Features, ", ") + "]"
		}

		cli.Note("%-30s %-10s %-8s %s%s", pkg.Name, pkg.Source, confidence, status, featStr)

		resolved = append(resolved, resolvedPackage{
			pkg:        pkg,
			confidence: confidence,
			features:   req.Features,
		})
	}

	return resolved, nil
}

// filterLowConfidence handles low confidence packages based on config.
func filterLowConfidence(resolved []resolvedPackage, cfg *loreDeployConfig) ([]resolvedPackage, error) {
	var hasLow bool
	for _, rp := range resolved {
		if rp.confidence == lorepackage.ConfidenceLow {
			hasLow = true
			break
		}
	}

	if !hasLow || cfg.Force {
		return resolved, nil
	}

	if cfg.KnownOnly {
		var filtered []resolvedPackage
		for _, rp := range resolved {
			if rp.confidence != lorepackage.ConfidenceLow {
				filtered = append(filtered, rp)
			} else {
				cli.Warn("Skipping %s (LOW confidence, --known-only specified)", rp.pkg.Name)
			}
		}
		if len(filtered) == 0 {
			return nil, fmt.Errorf("no packages remaining after filtering low confidence")
		}
		return filtered, nil
	}

	// Prompt user
	cli.Warn("Some packages have LOW confidence (not verified to exist).")
	cli.Warn("Use --force to proceed or --known-only to skip them.")
	cli.Note("Proceed anyway? [y/N]")

	var response string
	//nolint:errcheck // diagnose-ignored-error: failed read cancels; see docs/architecture/2.8-eventing-infrastructure.md
	_, _ = fmt.Scanln(&response)
	if !strings.EqualFold(response, "y") {
		return nil, fmt.Errorf("deployment canceled by user")
	}
	return resolved, nil
}

// executeDeployments plans every resolved package, then runs each planned graph.
//
// Every package is planned before any deploys, so a platform directory that breaks the selector grammar in any of
// them refuses the run before anything changes (#944, Q19).
//
// Parameters:
//   - `ctx`: the deployment's context.
//   - `resolved`: the packages, in the order they deploy.
//   - `cfg`: the deploy configuration.
//
// Returns:
//   - `error`: the refusal, or the last package's build or run error.
func executeDeployments(ctx context.Context, resolved []resolvedPackage, cfg *loreDeployConfig) error {
	if ctx == nil {
		ctx = context.Background()
	}

	planned, err := planDeployments(resolved, cfg, Build)
	if err != nil {
		return err
	}

	cli.Note("Deploying packages...")

	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}

	spec := op.NewRuntimeEnvironmentSpec("lore").
		WithStatus(cli.UI()).
		WithRoot(wd).
		WithApplication(&application.Application{
			Name:  "lore",
			Flags: map[string]any{"dry-run": cfg.DryRun},
		})

	var lastErr error
	for _, p := range planned {
		if p.err != nil {
			cli.Error("Error building graph for %q: %v", p.name, p.err)
			lastErr = p.err
			continue
		}

		if len(p.graph.Nodes()) == 0 {
			if cfg.Verbose {
				cli.Note("No actions for %q", p.name)
			}
			continue
		}

		executor := op.NewGraphExecutor(p.graph, spec)
		if _, err := executor.Run(ctx, nil); err != nil {
			cli.Error("Error deploying %q: %v", p.name, err)
			lastErr = err
			continue
		}
	}

	return lastErr
}

// plannedDeployment is one package's plan: its graph, or the error building it.
type plannedDeployment struct {
	name  string
	graph *op.Graph
	err   error
}

// planDeployments builds every package's graph before any is run.
//
// A platform directory that breaks the selector grammar, in any package, refuses the run: the error lists every such
// directory of every package, and nothing is planned. A build error of another kind is kept with its package, which
// the run skips.
//
// Parameters:
//   - `resolved`: the packages, in the order they deploy.
//   - `cfg`: the deploy configuration.
//   - `build`: builds one package's graph: [Build].
//
// Returns:
//   - `[]plannedDeployment`: every package's plan, in order; nil with a refusal.
//   - `error`: every package's [*lorepackage.GrammarRefusal], joined.
func planDeployments(resolved []resolvedPackage, cfg *loreDeployConfig,
	build func(BuildConfig) (*BuildResult, error)) ([]plannedDeployment, error) {

	var planned []plannedDeployment
	var refusals []error

	for _, rp := range resolved {
		buildResult, err := build(BuildConfig{
			Packages: []string{rp.pkg.Name},
			Features: mergeFeatures(rp.features, cfg.GlobalFeatures),
			DryRun:   cfg.DryRun,
		})

		var refusal *lorepackage.GrammarRefusal
		switch {
		case errors.As(err, &refusal):
			refusals = append(refusals, refusal)
		case err != nil:
			planned = append(planned, plannedDeployment{name: rp.pkg.Name, err: err})
		default:
			planned = append(planned, plannedDeployment{name: rp.pkg.Name, graph: buildResult.Graph})
		}
	}

	if len(refusals) > 0 {
		return nil, errors.Join(refusals...)
	}
	return planned, nil
}

// mergeFeatures combines per-package features with global features, deduplicating.
func mergeFeatures(pkg, global []string) []string {
	seen := make(map[string]bool)
	var merged []string

	for _, f := range pkg {
		if !seen[f] {
			seen[f] = true
			merged = append(merged, f)
		}
	}
	for _, f := range global {
		if !seen[f] {
			seen[f] = true
			merged = append(merged, f)
		}
	}

	return merged
}

func newUpgradeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "upgrade [@<receipt>]",
		Short: "Upgrade previously deployed packages to newer versions",
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("upgrade: not yet implemented")
		},
	}
	return cmd
}

func newDecommissionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "decommission [@<receipt>] [<package>...]",
		Short: "Remove packages and clean up their resources",
		Long:  `Remove packages and clean up their resources.`,
		Example: `  lore decommission @workstation
  lore decommission docker kubectl`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("decommission: not yet implemented")
		},
	}

	return cmd
}

func newReconcileCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "reconcile @<receipt>",
		Short: "Compare deployment receipts against actual system state",
		Long: `Compare expected state (from receipt) against actual system state and report drift.

Use this to verify that your system matches what was deployed, detect
configuration changes, or audit compliance.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("reconcile: not yet implemented")
		},
	}
	return cmd
}

func newBundleCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "bundle @<manifest> <output>",
		Short: "Create self-extracting deployment bundles for air-gapped environments",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("bundle: not yet implemented")
		},
	}

	cmd.Flags().String("platform", "", "Target platform (e.g., linux/fedora)")
	cmd.Flags().StringArray("include-repo", nil, "Include repository in bundle")

	return cmd
}

func newManifestCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "manifest <subcommand>",
		Short: "Create and manage package lifecycle manifests",
	}

	createCmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Scaffold a new package manifest",
		Long: `Scaffold a new package manifest in the staging directory.

Use --ai for AI-assisted creation from documentation.
Use --from to import from existing scripts or directories.
Use --from-url to import from upstream documentation.`,
		Example: `  lore manifest create mypackage
  lore manifest create postgresql --ai --from-url https://postgresql.org/download/
  lore manifest create pandoc --from ~/scripts/install-pandoc/`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("manifest create: not yet implemented")
		},
	}
	createCmd.Flags().Bool("ai", false, "Enable AI-assisted creation")
	createCmd.Flags().String("from", "", "Import from existing scripts or directory")
	createCmd.Flags().String("from-url", "", "Import from upstream documentation URL")
	createCmd.Flags().Bool("resume", false, "Resume interrupted AI session")
	cmd.AddCommand(createCmd)

	cmd.AddCommand(&cobra.Command{
		Use:   "validate <name>",
		Short: "Validate a package manifest",
		Long: `Validate a package manifest against the schema.

Checks:
  - Schema validity (lifecycle.yaml conforms to schema)
  - Phase files exist (referenced .star files present)
  - Starlark syntax (files parse without errors)
  - Contract compliance (each phase has main() function)
  - Feature consistency (features match phase conditionals)
  - Platform coverage (conditionals cover declared platforms)`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("manifest validate: not yet implemented")
		},
	})

	testCmd := &cobra.Command{
		Use:   "test <name>",
		Short: "Dry-run a package manifest on current system",
		Long: `Test a package manifest without modifying the system.

Shows what each phase would do. Use --with to test specific features.
Use --set to test with specific settings. Use --debug for verbose output.`,
		Example: `  lore manifest test mypackage
  lore manifest test mypackage --with completions --with debug-symbols
  lore manifest test mypackage --set shell=zsh`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("manifest test: not yet implemented")
		},
	}
	testCmd.Flags().StringArray("with", nil, "Enable feature for testing")
	testCmd.Flags().StringArray("set", nil, "Set setting value (key=value)")
	testCmd.Flags().Bool("debug", false, "Show debug-level messages")
	testCmd.Flags().String("break", "", "Break at specific phase (prepare, install, provision, verify)")
	cmd.AddCommand(testCmd)

	cmd.AddCommand(&cobra.Command{
		Use:   "show <name>",
		Short: "Display package manifest details",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("manifest show: not yet implemented")
		},
	})

	updateCmd := &cobra.Command{
		Use:   "update <name>",
		Short: "Modify an existing package manifest",
		Long: `Update an existing package manifest.

Add new features, platform support, or import updates from documentation.`,
		Example: `  lore manifest update docker --add-feature gpu-support
  lore manifest update docker --add-platform windows
  lore manifest update docker --from-url https://docs.docker.com/engine/install/`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("manifest update: not yet implemented")
		},
	}
	updateCmd.Flags().String("add-feature", "", "Add a new feature to the package")
	updateCmd.Flags().String("add-platform", "", "Add platform support")
	updateCmd.Flags().String("from-url", "", "Import updates from documentation URL")
	cmd.AddCommand(updateCmd)

	return cmd
}

func newSearchCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search available packages in the registry and native package managers",
		Long: `Search for packages across the lore registry and native package managers.

Results show the package source and confidence level:
  HIGH   - PkgPath is in the lore registry with full lifecycle support
  MEDIUM - PkgPath found in native PM and verified to exist
  LOW    - PkgPath synthesized but not verified

Use --lore-only to search only the lore lorepackage.
Use --native-only to search only the native package manager.`,
		Example: `  lore search docker
  lore search kubectl --lore-only
  lore search ripgrep --limit 10`,
		Args: cobra.ExactArgs(1),
		RunE: runSearch,
	}

	cmd.Flags().String("platform", "", "Filter by platform")
	cmd.Flags().Bool("lore-only", false, "Search only the lore registry")
	cmd.Flags().Bool("native-only", false, "Search only the native package manager")
	cmd.Flags().Int("limit", 25, "Maximum results per source")

	return cmd
}

// runSearch searches the registry for packages, and emits what it finds.
//
// Parameters:
//   - `cmd`: the running command, with its flags.
//   - `args`: the operands: the query.
//
// Returns:
//   - `error`: the registry can't be opened or searched, or the result can't be rendered.
func runSearch(cmd *cobra.Command, args []string) error {
	query := args[0]

	loreOnly, _ := cmd.Flags().GetBool("lore-only")     //nolint:errcheck // flag registered by AddCommand
	nativeOnly, _ := cmd.Flags().GetBool("native-only") //nolint:errcheck // flag registered by AddCommand
	limit, _ := cmd.Flags().GetInt("limit")             //nolint:errcheck // flag registered by AddCommand

	// Create registry client
	regClient, err := lorepackage.NewRegistry()
	if err != nil {
		return fmt.Errorf("creating registry client: %w", err)
	}

	// Build search options
	opts := lorepackage.SearchOptions{
		IncludeLore:   !nativeOnly,
		IncludeNative: !loreOnly,
		Limit:         limit,
	}

	// Perform search
	results, err := regClient.Search(query, opts)
	if err != nil {
		return fmt.Errorf("search failed: %w", err)
	}

	if len(results) == 0 {
		cli.Note("No packages found matching %q", query)
	}

	// The results are the result, an empty list as much as a long one: a script that counts them needs a list to count.
	// The shared table aligns by rune and truncates nothing, which is where #741's byte-count cut goes away;
	// `installed` is a column rather than an asterisk glued to the name.
	return cli.Emit(cmd, searchRows(results))
}

// searchRow is one search result as the pipeline renders it: field names are the JSON the user sees.
type searchRow struct {
	Name        string `json:"name"`
	Source      string `json:"source"`
	Confidence  string `json:"confidence"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Installed   bool   `json:"installed"`
}

// searchRows projects the registry's results onto the rows the pipeline renders.
//
// Parameters:
//   - `results`: the registry's search results, in its order.
//
// Returns:
//   - `[]searchRow`: one row per result, descriptions intact.
func searchRows(results []lorepackage.SearchResultItem) []searchRow {

	rows := make([]searchRow, 0, len(results))
	for _, r := range results {
		rows = append(rows, searchRow{
			Name:        r.Name,
			Source:      string(r.Source),
			Confidence:  r.Confidence.String(),
			Version:     r.Version,
			Description: r.Description,
			Installed:   r.Installed,
		})
	}
	return rows
}

func newListCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List deployed packages from pipeline receipts",
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("list: not yet implemented")
		},
	}

	return cmd
}

func newResolveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "resolve <package>",
		Short: "Show how a package would be installed on this platform",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("resolve: not yet implemented")
		},
	}
	return cmd
}

func newUpdateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Synchronize the local registry cache from the central registry",
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("update: not yet implemented")
		},
	}
	return cmd
}

func newOnboardCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "onboard --from <source> [<dir>]",
		Short: "Parse wiki or script and generate packages-manifest.yaml and config",
		Long: `Parse an onboarding wiki page or setup script and generate both a
packages-manifest.yaml file and a config/ directory with configuration files.

Lore uses AI to extract installation steps, map them to known registry packages,
and flag org-specific items for human review.

After onboarding, use 'lore deploy @packages-manifest.yaml' to install software,
then 'writ adopt --from-receipt' to bring the generated config into your
environment repository.`,
		Example: `  lore onboard --from https://wiki.acme.com/backend-setup
  lore onboard --from ~/scripts/setup.sh
  lore onboard --from ~/scripts/setup.sh ./packages   # write the manifest there

  # Full workflow:
  lore onboard --from https://wiki.acme.com/setup
  lore deploy @packages-manifest.yaml
  writ adopt --from-receipt`,
		Args: cobra.MaximumNArgs(1),
		RunE: runOnboard,
	}

	cmd.Flags().String("from", "", "Source URL or file path")
	cmd.Flags().Bool("explain", false, "Show detailed reasoning for each confidence decision")
	cmd.Flags().Int("max-fetches", 5, "Maximum additional URLs to fetch")
	//nolint:errcheck // diagnose-ignored-error: registered above; see docs/architecture/2.8-eventing-infrastructure.md
	_ = cmd.MarkFlagRequired("from")

	return cmd
}

func runOnboard(cmd *cobra.Command, args []string) error {

	ctx := cmd.Context()
	cfg := parseLoreOnboardConfig(cmd, args)

	aiProvider, err := newOnboardProvider()
	if err != nil {
		return err
	}

	reg, err := syncedRegistry(ctx)
	if err != nil {
		return err
	}

	cli.Note("Analyzing %s...", cfg.Source)

	result, err := onboard.Run(ctx, onboard.Options{
		Source:     cfg.Source,
		OutputDir:  cfg.OutputDir,
		Verbose:    cfg.Verbose,
		Explain:    cfg.Explain,
		Provider:   aiProvider,
		RegClient:  reg,
		MaxFetches: cfg.MaxFetches,
	})
	if err != nil {
		return err
	}

	reportOnboardResult(result)

	if err := writeOnboardManifest(cfg.OutputDir, result); err != nil {
		return err
	}

	// The manifest on disk is the side effect; the discovery is the result, and the pipeline renders it.
	return cli.Emit(cmd, result)
}

// parseLoreOnboardConfig reads the onboard flags and operand into a configuration value.
//
// Parameters:
//   - `cmd`: the command whose flags [newOnboardCmd] registered.
//   - `args`: the positional operands; the first, if present, is the output directory.
//
// Returns:
//   - `*loreOnboardConfig`: the values, with `OutputDir` defaulted to the working directory.
func parseLoreOnboardConfig(cmd *cobra.Command, args []string) *loreOnboardConfig {

	source, _ := cmd.Flags().GetString("from")         //nolint:errcheck // flag registered by AddCommand
	verbose, _ := cmd.Flags().GetBool("verbose")       //nolint:errcheck // the root's --verbose, inherited
	explain, _ := cmd.Flags().GetBool("explain")       //nolint:errcheck // flag registered by AddCommand
	maxFetches, _ := cmd.Flags().GetInt("max-fetches") //nolint:errcheck // flag registered by AddCommand

	// A destination is a positional operand, never a flag (10-command-line-interface.md §4).
	outputDir := "."
	if len(args) > 0 {
		outputDir = args[0]
	}

	return &loreOnboardConfig{
		Source:     source,
		OutputDir:  outputDir,
		Verbose:    verbose,
		Explain:    explain,
		MaxFetches: maxFetches,
	}
}

// loreOnboardConfig holds parsed configuration for lore onboard.
type loreOnboardConfig struct {
	Source     string
	OutputDir  string
	Verbose    bool
	Explain    bool
	MaxFetches int
}

// newOnboardProvider constructs the AI provider named by the lore.model configuration.
//
// Returns:
//   - `model.Provider`: the constructed provider.
//   - `error`: non-nil when no provider is configured, or when construction fails.
func newOnboardProvider() (model.Provider, error) {

	providerName := viper.GetString("lore.model.provider")
	if providerName == "" {
		return nil, fmt.Errorf("AI provider required; configure with 'lore config model'")
	}

	aiProvider, err := model.NewProvider(config.ModelConfig{
		Provider: providerName,
		Name:     viper.GetString("lore.model.model"),
		Endpoint: viper.GetString("lore.model.endpoint"),
		APIKey:   viper.GetString("lore.model.api_key"),
	})
	if err != nil {
		return nil, fmt.Errorf("creating AI provider: %w", err)
	}

	return aiProvider, nil
}

// syncedRegistry returns the package registry, syncing it first when it does not yet exist.
//
// Parameters:
//   - `ctx`: the context governing the sync.
//
// Returns:
//   - `*lorepackage.Registry`: the registry, ready to query.
//   - `error`: non-nil when construction or the sync fails.
func syncedRegistry(ctx context.Context) (*lorepackage.Registry, error) {

	reg, err := lorepackage.NewRegistry()
	if err != nil {
		return nil, fmt.Errorf("creating registry: %w", err)
	}

	if !reg.Exists() {
		cli.Note("Syncing registry...")
		if _, err := reg.Sync(ctx, registry.SyncOptions{}); err != nil {
			return nil, fmt.Errorf("syncing registry: %w", err)
		}
	}

	return reg, nil
}

// reportOnboardResult prints the discovered product, the complexity rating, and the slot count.
//
// Parameters:
//   - `result`: the completed onboard result.
func reportOnboardResult(result *onboard.Result) {

	if result.Product != nil {
		cli.Success("Discovered: %s (%s)", result.Product.Name, result.Product.Category)
		if result.Product.Vendor != "" {
			cli.Note("  Vendor: %s", result.Product.Vendor)
		}
		if result.Product.Version != "" {
			cli.Note("  Version: %s", result.Product.Version)
		}
	}

	if result.Complexity != nil {
		switch result.Complexity.Rating {
		case "simple":
			cli.Note("Complexity: simple")
		case "moderate":
			cli.Note("Complexity: moderate")
		case "complex":
			cli.Warn("Complexity: complex")
			for _, concern := range result.Complexity.Concerns {
				cli.Warn("  - %s", concern)
			}
		}
	}

	if len(result.Slots) > 0 {
		cli.Note("Extracted %d configuration slots", len(result.Slots))
	}
}

// writeOnboardManifest writes the generated manifest and prints the next steps.
//
// Parameters:
//   - `outputDir`: the directory receiving packages-manifest.yaml.
//   - `result`: the completed onboard result carrying the manifest text.
//
// Returns:
//   - `error`: non-nil when the manifest cannot be written.
func writeOnboardManifest(outputDir string, result *onboard.Result) error {

	manifestPath := filepath.Join(outputDir, "packages-manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(result.Manifest), 0o600); err != nil {
		return fmt.Errorf("writing manifest: %w", err)
	}

	cli.Success("Wrote %s", manifestPath)
	cli.Note("")
	cli.Note("Next steps:")
	cli.Note("  1. Review the generated manifest")
	cli.Note("  2. lore deploy @packages-manifest.yaml")

	return nil
}

func newInspectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "inspect <package>",
		Short: "Show detailed information about a package",
		Long: `Show detailed information about a package.

Displays the resolved lifecycle manifest, platform support, features,
dependencies, and deployment history for a package.

Output is JSON by default for scripting. Use --output for alternatives.`,
		Example: `  lore inspect docker
  lore inspect kubectl -o yaml
  lore inspect docker -o 'template={{.receiver_name}}\t{{.version}}'`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("inspect: not yet implemented")
		},
	}

	return cmd
}

func newPublishCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "publish <name>",
		Short: "Submit a package manifest to the registry",
		Long: `Submit a validated package manifest to the lorepackage.

Runs final validation, creates a pull request for community review,
and triggers automated testing on macOS, Linux, and Windows.`,
		Example: `  lore publish mypackage`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("publish: not yet implemented")
		},
	}

	return cmd
}

func newAuditCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "View security audit log entries",
		Long: `View security audit log entries.

The audit log records security-sensitive actions:
  - pmm.fetch: PkgPath fetch with signature status
  - pmm.verify: Signature verification results
  - privilege.request: Sudo/elevation requests
  - binary.download: Upstream binary downloads with hash verification
  - phase.execute: Pipeline phase execution

Log location: ~/.local/share/lore/audit.log`,
		Example: `  lore audit
  lore audit --since 7d
  lore audit --package kubectl
  lore audit --event privilege`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("audit: not yet implemented")
		},
	}

	cmd.Flags().String("since", "", "Show entries since duration (e.g., 7d, 24h)")
	cmd.Flags().String("package", "", "Filter by package name")
	cmd.Flags().String("event", "", "Filter by event type (pmm.fetch, pmm.verify, privilege, binary, phase)")

	return cmd
}
