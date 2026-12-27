// SPDX-License-Identifier: Apache-2.0
// Copyright Noble Factor. All rights reserved.

package lint

import (
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestDefaultGolangciConfigTracksRepoConfig asserts that the embedded seed template keeps step with our .golangci.yaml.
//
// The repository config is the canonical, hardened through the lint ladder; the embedded template seeds new repos
// ("NobleFactor defaults") and must match it semantically, minus the linters and the exclusions declared repo-specific
// below. A failure means a config change did not flow into the template, or a new repo-specific linter or exclusion is
// missing from the declaration.
func TestDefaultGolangciConfigTracksRepoConfig(t *testing.T) {

	// Linters that hold rules of devlore-cli's own (10-command-line-interface.md, section 14). They never ship in the
	// template, and neither do the exclusions that serve them alone.
	repoSpecificLinters := []string{"depguard", "forbidigo", "nolintlint"}

	// Exclusion rules whose `path` names devlore-cli-only packages; they never ship in the template.
	repoSpecificRulePaths := map[string]bool{
		"pkg/op/provider/(json|yaml)/": true,
	}

	repoBytes, err := os.ReadFile("../../../../.golangci.yaml")
	if err != nil {
		t.Fatalf("reading repository config: %v", err)
	}

	var repoConfig, templateConfig map[string]any
	if err := yaml.Unmarshal(repoBytes, &repoConfig); err != nil {
		t.Fatalf("parsing repository config: %v", err)
	}
	if err := yaml.Unmarshal([]byte(defaultGolangciConfig), &templateConfig); err != nil {
		t.Fatalf("parsing embedded template: %v", err)
	}

	linters, ok := repoConfig["linters"].(map[string]any)
	if !ok {
		t.Fatal("repository config has no linters mapping")
	}
	enabled, ok := linters["enable"].([]any)
	if !ok {
		t.Fatal("repository config has no linters.enable sequence")
	}
	settings, ok := linters["settings"].(map[string]any)
	if !ok {
		t.Fatal("repository config has no linters.settings mapping")
	}
	repoSpecific := func(name any) bool { return slices.Contains(repoSpecificLinters, fmt.Sprint(name)) }
	common := func(name any) bool { return !repoSpecific(name) }
	linters["enable"] = slices.DeleteFunc(enabled, repoSpecific)
	maps.DeleteFunc(settings, func(name string, _ any) bool { return repoSpecific(name) })
	exclusions, ok := linters["exclusions"].(map[string]any)
	if !ok {
		t.Fatal("repository config has no linters.exclusions mapping")
	}
	rules, ok := exclusions["rules"].([]any)
	if !ok {
		t.Fatal("repository config has no linters.exclusions.rules sequence")
	}

	var shared []any
	for _, rule := range rules {
		mapping, ok := rule.(map[string]any)
		if !ok {
			t.Fatalf("exclusion rule is not a mapping: %v", rule)
		}
		if path, _ := mapping["path"].(string); repoSpecificRulePaths[path] {
			continue
		}
		if names, _ := mapping["linters"].([]any); len(names) > 0 && !slices.ContainsFunc(names, common) {
			continue
		}
		shared = append(shared, rule)
	}
	exclusions["rules"] = shared

	if !reflect.DeepEqual(repoConfig, templateConfig) {
		t.Fatal("defaultGolangciConfig has drifted from .golangci.yaml: " +
			"sync the embedded template with the repository config " +
			"(minus the declared repo-specific linters and exclusions)")
	}
}
