# SPDX-License-Identifier: Apache-2.0
# Copyright (c) 2025-2026 Noble Factor. All rights reserved.

# This Makefile installs no tools: whoever owns a machine does, and CI's workflow does. It runs each tool by its name,
# from PATH, and names the version it expects. `make help-full` shows the manual, docs/devlore-cli.1.

# Every recipe is bash. On Windows, make may find no bash on PATH and run a recipe under cmd.exe, so this finds the one
# of Git for Windows (#865). It takes the 8.3 path, because make hands SHELL to the system as it is, and a space would
# split it.
ifeq ($(OS),Windows_NT)
  GIT_BASH := $(firstword $(wildcard C:/PROGRA~1/Git/bin/bash.exe C:/PROGRA~1/Git/usr/bin/bash.exe \
                                     $(subst \,/,$(LOCALAPPDATA))/Programs/Git/bin/bash.exe))
  ifneq ($(GIT_BASH),)
    SHELL := $(GIT_BASH)
  else ifeq ($(wildcard C:/Program?Files/Git/bin/bash.exe),)
    $(error This Makefile runs under the bash of Git for Windows, and found none)
  else
    SHELL := bash
  endif
else
  SHELL := bash
endif
.SHELLFLAGS := -o errexit -o nounset -o pipefail -c
.ONESHELL:
.SILENT:

# An older make than 3.82 ignores .ONESHELL without a word, and runs each line of a recipe in a shell of its own. macOS
# ships 3.81. The comparison is one of text, which holds until there is a make 10.
ifneq ($(firstword $(sort 3.82 $(MAKE_VERSION))),3.82)
$(error GNU make 3.82+ required, found $(MAKE_VERSION). Put a newer make first on PATH, or invoke gmake)
endif

## PARAMETERS

# The version that the programs carry, from the newest v* tag. Give one for a draft or a pre-release:
#   make dist DEVLORE_VERSION=v0.1.0-alpha
DEVLORE_VERSION ?= $(shell git describe --tags --match "v*" --always --dirty 2>/dev/null || echo "dev")

VERSION ?= $(DEVLORE_VERSION)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
# The commit's time, not the clock's, so that a rebuild of a commit gives the same bytes (#980).
BUILD_DATE ?= $(shell TZ=UTC git log -1 --format=%cd --date=format-local:%Y-%m-%dT%H:%M:%SZ 2>/dev/null || echo "none")

# One value each for the whole run, sub-makes included. As they stand above, make would ask git again at every use, and
# generated files can make the tree dirty halfway.
VERSION := $(VERSION)
COMMIT := $(COMMIT)
BUILD_DATE := $(BUILD_DATE)
export VERSION COMMIT BUILD_DATE

# The channel that `self upgrade` follows from this build, and whether it takes that channel's pre-releases (#947). A
# local build has none. The release workflow gives both:
#   make dist CHANNEL=develop PRERELEASE=true
CHANNEL ?=
PRERELEASE ?=

ifneq ($(filter-out develop release,$(CHANNEL))$(word 2,$(CHANNEL)),)
$(error CHANNEL is "$(CHANNEL)": a build's channel is develop or release)
endif
ifneq ($(filter-out true false,$(PRERELEASE))$(word 2,$(PRERELEASE)),)
$(error PRERELEASE is "$(PRERELEASE)": a build's pre-release switch is true or false)
endif

VERSION_PACKAGE := github.com/NobleFactor/devlore-cli/pkg/application
LDFLAGS := -ldflags "-X $(VERSION_PACKAGE).Version=$(VERSION) -X $(VERSION_PACKAGE).Commit=$(COMMIT) \
	-X $(VERSION_PACKAGE).BuildDate=$(BUILD_DATE) -X $(VERSION_PACKAGE).Channel=$(CHANNEL) \
	-X $(VERSION_PACKAGE).Prerelease=$(PRERELEASE)"

# Where `make install` puts the programs, their man pages, completions and configuration.
PREFIX ?= ~/.local

# The platforms to build for: `host`, `all`, or a list such as "linux/amd64 darwin/arm64". It stays empty here, because
# each target has a default of its own: the host for build, and all for dist.
PLATFORM ?=
ALL_PLATFORMS := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64
expand = $(if $(filter all,$(1)),$(ALL_PLATFORMS),$(if $(filter host,$(1)),$(HOST_GOOS)/$(HOST_GOARCH),$(1)))
select = $(call expand,$(if $(PLATFORM),$(PLATFORM),$(1)))

# The star that generates code and runs the lint checks: the last known good one, once `make star-lkg` has saved it, and
# this tree's own until then. star is built from the code that it generates, so a change can leave one that doesn't
# build or start, and can't generate the code that would repair it. The saved one can.
STAR ?= $(or $(wildcard build/star.lkg),build/star)

# The tools whose version decides what a check finds. CI and every machine use the same ones, and each month's update
# moves them to the newest release (#1019). CI reads them here: make -s print-GOCYCLO_VERSION
GOLANGCI_LINT_VERSION ?= v2.16.0
GOCYCLO_VERSION ?= v0.6.0

# The organization's PowerShell check, its settings and its analyzer's version are in the base layer (#964). CI names a
# checkout of it. Elsewhere it is the one that writ has registered.
BASE_LAYER ?= $(shell writ repo list --filter layer=base --filter state=registered --jq '.[].root' --output value \
	2>/dev/null)
PSSCRIPTANALYZER_VERSION ?= $(shell sed -n 's/^readonly PSSCRIPTANALYZER_VERSION=//p' \
	'$(BASE_LAYER)/.github/scripts/Install-CITools.sh' 2>/dev/null)

## VARIABLES

P := pkg/op/provider
SP := cmd/star/provider

# What runs on this machine is built for it, whatever GOOS and GOARCH say. The code is pure Go, so nothing needs cgo.
HOST_GOOS := $(shell go env GOHOSTOS)
HOST_GOARCH := $(shell go env GOHOSTARCH)
HOST_GOEXE := $(if $(filter windows,$(HOST_GOOS)),.exe,)
HOST_GO := GOOS=$(HOST_GOOS) GOARCH=$(HOST_GOARCH) CGO_ENABLED=0 go
HOST_DIR := build/$(HOST_GOOS)-$(HOST_GOARCH)

# Products ship: each is built for every platform selected, as build/<goos>-<goarch>/<name>. Tools act on this checkout,
# and are built for this machine alone, as build/<name>. lore and writ are used here too, so each has a copy there.
PRODUCTS := lore star writ
TOOLS := devlore-docs devlore-test
HOST_COPIES := lore writ

## TARGETS

.PHONY: all help help-short help-full \
	build star star-lkg install clean \
	test test-race test-scenario cover \
	vet vet-all lint lint-all golangci-lint-pinned shell-lint complexity powershell-lint \
	quality-gate test-release test-installers check check-all \
	dev docs dist dist-all checksums dist-clean \
	inventory generate committed-code

##@ Help

# A target that someone runs has a `## ` comment on its rule, and an entry in the manual. A test compares the two. The
# rule for the providers doesn't show what to type, so its comment says that first.
help: help-short ## Show one line for each target (alias: help-short)

help-short: ## Show one line for each target
	printf 'Usage: make <target> [VAR=VALUE]\n\nTargets:\n'
	awk -F ':.*## ' '
		/^##@ / { printf "\n%s\n", substr($$0, 5) }
		/^[a-zA-Z0-9_.%-]+:.*## / { printf "  %-24s%s\n", $$1, $$2 }
		/^[$$].*:.*## / { split($$2, comment, ": "); printf "  %-24s%s\n", comment[1], comment[2] }
	' $(MAKEFILE_LIST)
	printf '\nRun `make help-full` for the manual, including every VAR=VALUE.\n'

help-full: ## Show the manual: every target and every variable (man page)
	man ./docs/devlore-cli.1

print-%: ## Print a variable's value, for a script (make -s print-GOLANGCI_LINT_VERSION)
	echo '$($*)'

##@ Build

all: build ## Build everything (alias: build)

star: inventory ## Build the star code generator
	$(HOST_GO) build $(LDFLAGS) -o build/star ./cmd/star

# Run this only after `make check` passes. To go back to this tree's own star, delete build/star.lkg.
star-lkg: star ## Save build/star as the last known good star, which generates code from then on
	cp build/star build/star.lkg

# star comes from a make of its own. It is built from the inventory, which is scanned again once star has generated the
# code, and one make runs a target once. Go's build cache makes this cheap when nothing changed.
build/star: FORCE
	$(MAKE) star

# Another star takes the place of this tree's own, but never without a word.
ifneq ($(STAR),build/star)
$(STAR): FORCE
	echo "This make uses $(STAR), and not this tree's own star."
endif

FORCE:

build: generate ## Build every product for PLATFORM (default: this machine), the tools and the CLI reference
	for platform in $(call select,host); do
		os=$${platform%/*}
		arch=$${platform#*/}
		ext=""
		if [ "$$os" = "windows" ]; then ext=".exe"; fi
		mkdir -p build/$$os-$$arch
		for product in $(PRODUCTS); do
			GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build $(LDFLAGS) -o build/$$os-$$arch/$$product$$ext ./cmd/$$product
		done
	done
	for tool in $(TOOLS) $(HOST_COPIES); do
		$(HOST_GO) build $(LDFLAGS) -o build/$$tool$(HOST_GOEXE) ./cmd/$$tool
	done
	build/devlore-docs$(HOST_GOEXE) --output-dir=docs/cli --version=$(VERSION)
	# The linker says nothing about an -X flag for a symbol that doesn't exist, so this asks a program what it carries.
	# build/writ runs on this machine, whatever PLATFORM says, and has the same flags as the products.
	stamped="$$(build/writ$(HOST_GOEXE) version --short --output value)"
	if [ "$$stamped" != "$(VERSION)" ]; then
		echo "ERROR: version stamp did not bind."
		echo "  build computed: $(VERSION)"
		echo "  binary reports: $$stamped"
		echo "  The -X paths in LDFLAGS name symbols that do not exist — check $(VERSION_PACKAGE)."
		exit 1
	fi
	# A release without its channel would refuse every plain `self upgrade`.
	if [ -n "$(CHANNEL)" ]; then
		computed="$(CHANNEL) $(if $(filter true,$(PRERELEASE)),true,false)"
		reported="$$(build/writ$(HOST_GOEXE) version --output 'template={{.channel}} {{.prerelease}}')"
		if [ "$$reported" != "$$computed" ]; then
			echo "ERROR: channel stamp did not bind."
			echo "  build computed: $$computed"
			echo "  binary reports: $$reported"
			echo "  The -X paths in LDFLAGS name symbols that do not exist — check $(VERSION_PACKAGE)."
			exit 1
		fi
	fi

install: build ## Install lore, star, and writ via self install (PREFIX=~/.local)
	$(HOST_DIR)/lore$(HOST_GOEXE) self install $(PREFIX)
	$(HOST_DIR)/star$(HOST_GOEXE) self install $(PREFIX)
	$(HOST_DIR)/writ$(HOST_GOEXE) self install $(PREFIX)

clean: ## Remove build artifacts
	rm -rf build/

##@ Test

# Which tests run: `all` of them, or the untagged ones and those of the tags given, `integration` or `e2e`.
#   make test TAGS=             # untagged only
#   make test TAGS=integration  # untagged and integration
TAGS ?= all
ifeq ($(TAGS),all)
  _TAGS := integration,e2e
else
  _TAGS := $(TAGS)
endif
GO_TEST := go test $(if $(_TAGS),-tags '$(_TAGS)') ./...

# No target takes a result from Go's test cache (-count=1): some tests build a program and run it, and the cache can't
# see that the program changed.
test: generate ## Run tests (TAGS=all|integration|e2e|"", default: all)
	$(GO_TEST) -count=1 -timeout 60s

test-race: generate ## Run tests with race detector (TAGS=all|integration|e2e|"", default: all)
	export CGO_ENABLED=1
	race=-race
	if ! go list -race errors >/dev/null 2>&1; then
		message="race detector unavailable on $$(go env GOOS)/$$(go env GOARCH) -- tests run UNINSTRUMENTED"
		if [ -n "$${GITHUB_ACTIONS:-}" ]; then
			echo "::warning title=Race detector unavailable::$$message"
		fi
		echo "WARNING: $$message"
		export CGO_ENABLED=0
		race=
	fi
	$(GO_TEST) -count=1 $$race -timeout 120s

test-scenario: build ## Run every scenario: the real binaries driven end to end in a sandbox
	# Every test of both packages, with their switches on, so that no scenario can be left out (#1045).
	export WRIT_SCENARIO_RUN=1 DEVLORE_SCENARIO_RUN=1
	go test -p 1 -v -count=1 -timeout 40m ./cmd/writ ./cmd/scenario

cover: generate ## Report the coverage of each package and the total, and write coverage.out (it isn't a check)
	$(GO_TEST) -count=1 -coverprofile=coverage.out -timeout 120s || true
	go tool cover -func=coverage.out | tail -1

##@ Quality

vet: ## Run go vet
	go vet ./...

# go vet and golangci-lint pass over the files of another system, so each runs once for each (#373).
vet-all: ## Run go vet under every supported GOOS
	GOOS=linux go vet ./...
	GOOS=darwin go vet ./...
	GOOS=windows go vet ./...

lint-all: golangci-lint-pinned ## Run golangci-lint under every supported GOOS
	GOOS=linux golangci-lint run
	GOOS=darwin golangci-lint run
	GOOS=windows golangci-lint run

# Two versions disagree about the same source: 2.13.1 found four real faults that 2.12.2 didn't (#669).
golangci-lint-pinned: ## Verify the pinned golangci-lint is the one on PATH
	found="$$(golangci-lint version --short || true)"
	if [ "$${found#v}" != "$(GOLANGCI_LINT_VERSION:v%=%)" ]; then
		echo "ERROR: golangci-lint on PATH is $${found:-missing}, expected $(GOLANGCI_LINT_VERSION)." >&2
		exit 1
	fi

lint: golangci-lint-pinned | $(STAR) ## Run golangci-lint through star, as CI does
	$(STAR) lint go ./...

shell-lint: | $(STAR) ## Lint shell scripts through star, as CI does
	$(STAR) lint shell .

complexity: ## Check cyclomatic complexity (max 20)
	command -v gocyclo >/dev/null ||
		{ echo "ERROR: gocyclo isn't on PATH, expected $(GOCYCLO_VERSION)." >&2; exit 1; }
	gocyclo -over 20 -ignore '_test\.go$$' .

powershell-lint: ## Lint every PowerShell script with the base layer's gate and analyzer version
	if [ -z "$(PSSCRIPTANALYZER_VERSION)" ]; then
		echo "ERROR: BASE_LAYER must name an up-to-date checkout of noblefactor-engprod, found '$(BASE_LAYER)'." >&2
		exit 1
	fi
	pwsh -NoProfile -Command "Import-Module -Name PSScriptAnalyzer -RequiredVersion $(PSSCRIPTANALYZER_VERSION) \
		-ErrorAction Stop; & '$(BASE_LAYER)/.github/scripts/Test-PowerShell.ps1'"

# The checks prove this tree's own star, even when there is a saved one.
quality-gate check check-all: export STAR := build/star

# Every check of CI's quality-gate job, which runs this target, as `check` does (#670). It is one job because the
# ruleset requires that one: a check in another couldn't stop a merge (#964).
quality-gate: ## Run every check of CI's quality gate
	# One machine links every platform, because the code is pure Go.
	$(MAKE) build PLATFORM=all
	go mod tidy -diff
	# The build has just generated all the code, so this compares what star generates now with the committed code.
	git --no-pager diff --exit-code -- '*.gen.go' '*.gen_test.go'
	./scripts/Test-GuideFrontmatter.sh
	$(MAKE) vet-all
	# star's own lint, as its users run it, then golangci-lint by itself, in case star reports it wrong.
	build/star lint go ./...
	$(MAKE) lint-all
	build/star lint shell .
	build/star lint starlark .
	$(MAKE) powershell-lint
	$(MAKE) complexity
	$(MAKE) test-release

test-release: ## Check that a rerun of a release run produces the release the first run made
	bash scripts/Test-Release.sh

test-installers: ## Run both installer suites against this checkout's programs
	# Each suite builds a release under a version of its own, which these would outrank.
	unset VERSION COMMIT BUILD_DATE
	pwsh -NoProfile -File scripts/Test-InstallScript.ps1
	bash scripts/Test-InstallScript.sh

check: quality-gate ## Run the quality gate and the tests
	$(MAKE) test

check-all: ## Run everything CI runs that this machine can, and name the rest
	$(MAKE) quality-gate
	$(MAKE) test-race
	$(MAKE) test-scenario
	$(MAKE) test-installers
	host="$(HOST_GOOS)/$(HOST_GOARCH)"
	echo "check-all passed on $$host. CI alone runs:"
	for platform in $(ALL_PLATFORMS); do
		[ "$$platform" = "$$host" ] || echo "  test and scenario on $$platform"
	done
	echo "  the Installers workflow's install.ps1 legs, under Windows PowerShell 5.1 and PowerShell 7"
	echo "  the Installers workflow's install.sh legs on macOS, MacPorts included"

##@ Development

dev: ## Activate git hooks
	git config core.hooksPath .githooks
	echo "Hooks activated: .githooks/pre-commit"

docs: build ## Write the CLI reference into docs/cli, which every build does

##@ Distribution

dist: dist-all ## Build distribution archives with checksums
	$(MAKE) checksums

dist-all: ## Build distribution archives for PLATFORM (default: every supported platform)
	# This build proves that the stamps bind, which only this machine's own program can show, whatever PLATFORM says.
	$(MAKE) build PLATFORM=$(HOST_GOOS)/$(HOST_GOARCH)
	# A rebuild of a commit gives the same bytes (#980). -trimpath leaves the build's folder out of each program, and every
	# file in an archive has the commit's time, in name order, owned by 0:0. That takes GNU tar, for --sort and --mtime,
	# and GNU touch, for --date.
	tar_version=$$(tar --version 2>&1 || true)
	case "$$tar_version" in
		*"GNU tar"*) ;;
		*)
			echo "ERROR: make dist needs GNU tar, for a reproducible archive; tar is: $${tar_version%%$$'\n'*}" >&2
			exit 1
			;;
	esac
	epoch=$$(git log -1 --format=%ct)
	# Emptied first, because `checksums` hashes every archive that it finds here (#1034).
	rm -rf dist
	mkdir -p dist
	extensions=$$(git ls-files star/extensions)
	for platform in $(call select,all); do
		os=$${platform%/*}
		arch=$${platform#*/}
		ext=""
		archive_ext="tar.gz"
		if [[ "$$os" == "windows" ]]; then ext=".exe"; archive_ext="zip"; fi
		archive="devlore-cli_$(VERSION)_$${os}_$${arch}.$$archive_ext"
		stage="dist/.stage-$${os}-$${arch}"
		rm -rf "$$stage"
		mkdir -p "$$stage/share/devlore"
		echo "Building $$os/$$arch..."
		binaries=()
		for product in $(PRODUCTS); do
			GOOS=$$os GOARCH=$$arch CGO_ENABLED=0 go build -trimpath $(LDFLAGS) -o "$$stage/$$product$$ext" "./cmd/$$product"
			binaries+=("$$product$$ext")
		done
		# star's extensions travel at share/devlore/star/extensions, where star looks for them under its prefix (#918).
		# Only tracked files, so nothing of a dirty checkout gets into an archive.
		git ls-files -z star/extensions | tar --null -T - -cf - | tar -xf - -C "$$stage/share/devlore"
		if [[ "$$archive_ext" == "tar.gz" ]]; then
			tar --sort=name --mtime="@$$epoch" --owner=0 --group=0 --numeric-owner -cf - -C "$$stage" "$${binaries[@]}" share |
				gzip -n >"dist/$$archive"
			listed=$$(tar -tzf "dist/$$archive")
		else
			find "$$stage" -exec touch --no-dereference --date="@$$epoch" {} +
			(cd "$$stage" && find "$${binaries[@]}" share | LC_ALL=C sort | TZ=UTC zip -q -X -@ "../$$archive")
			listed=$$(unzip -Z1 "dist/$$archive")
		fi
		# The archive holds the products and the tracked extensions, and nothing else.
		expected=$$( { printf '%s\n' "$${binaries[@]}"; printf 'share/devlore/%s\n' $$extensions; } | LC_ALL=C sort)
		actual=$$(printf '%s\n' "$$listed" | grep -v '/$$' | LC_ALL=C sort)
		if [[ "$$expected" != "$$actual" ]]; then
			echo "ERROR: dist/$$archive does not hold exactly the products and star's extensions" >&2
			diff <(printf '%s\n' "$$expected") <(printf '%s\n' "$$actual") |
				sed -n 's/^< /  missing: /p; s/^> /  extra:   /p' >&2
			exit 1
		fi
		rm -rf "$$stage"
	done

checksums: ## Generate SHA-256 checksums for distribution archives
	cd dist && shasum -a 256 devlore-cli_$(VERSION)_*.* > devlore-cli_$(VERSION)_checksums.txt
	echo "Checksums written to dist/devlore-cli_$(VERSION)_checksums.txt"

dist-clean: ## Remove distribution archives
	rm -rf dist/

##@ Code generation

# Every folder with a provider.go, or with only a resource.go, as mem has. star can't generate code for elevator, whose
# compensation takes no activation record.
PROVIDERS := $(filter-out $(P)/elevator,$(patsubst %/,%,$(sort $(dir \
	$(wildcard $(P)/*/provider.go $(P)/*/resource.go $(SP)/*/provider.go $(SP)/*/resource.go)))))

# star generates every provider's code, every time, because a file's age doesn't say whether its code is right: a run
# can stop halfway, and a change to star or to its templates touches no provider. XDG_DATA_HOME names a folder that
# doesn't exist, which hides the commands installed for you: loading them makes each run take five times as long.
.PHONY: $(PROVIDERS)
$(PROVIDERS): | $(STAR) ## pkg/op/provider/<name>: Generate the code of one provider
	XDG_DATA_HOME="$(CURDIR)/build/none" $(STAR) devlore actions generate $@ --silent

inventory: ## Generate inventory files from op.Announce* call sites
	$(HOST_GO) run ./cmd/devlore-inventory pkg/op/inventory/inventory.gen.go github.com/NobleFactor/devlore-cli pkg/op
	$(HOST_GO) run ./cmd/devlore-inventory cmd/star/inventory/inventory.gen.go github.com/NobleFactor/devlore-cli cmd/star

# A build on Windows uses the committed code, because star isn't reliable there yet. The quality gate, on Linux, proves
# that the committed code is what star generates.
generate: $(if $(filter windows,$(HOST_GOOS)),committed-code,$(PROVIDERS)) ## Generate all code, the inventory included
	$(MAKE) inventory

committed-code:
	echo "On Windows, make generates no code yet: this uses the committed code."
