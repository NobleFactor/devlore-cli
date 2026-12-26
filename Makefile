# SPDX-License-Identifier: Apache-2.0
# Copyright (c) 2025-2026 Noble Factor. All rights reserved.

# This Makefile installs no tools: whoever owns a machine does, and CI's workflow does. It runs each tool by its name,
# from PATH, and names the version it expects. A recipe runs commands. What takes a program of its own is a script in
# scripts/. `make help-full` shows the manual, docs/devlore-cli.1.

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

MODULE := github.com/NobleFactor/devlore-cli
VERSION_PACKAGE := $(MODULE)/pkg/application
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

# Fails unless a command ends well and prints what it should: $(call expect,<what it tells>,<expected>,<command>)
# The shell compares, because Fedora's container has no diff, and Alpine's diff takes other options.
expect = found="$$($(3))"; [[ "$$found" == '$(2)' ]] || \
	{ echo "ERROR: $(1): expected '$(2)', found '$$found'" >&2; exit 1; }

## TARGETS

# A dry run, make -n, runs a recipe that calls make again as it is. So such a recipe does nothing else: what it needs
# besides has a target of its own.
.PHONY: all help help-short help-full \
	build host-build star star-lkg install clean \
	test test-race test-scenario cover \
	vet vet-all lint lint-all golangci-lint-pinned shell-lint starlark-lint complexity gocyclo-pinned powershell-lint \
	quality-gate committed-files test-release test-installers check check-all ci-only \
	dev docs dist dist-all checksums dist-clean \
	inventory generate committed-code other-star

##@ Help

# A target that someone runs has a `## ` comment on its rule, and an entry in the manual. A test compares what `make
# help` prints with the manual. scripts/Show-MakeHelp.awk says how to write the comment.
help: help-short ## Show one line for each target (alias: help-short)

help-short: ## Show one line for each target
	awk -f scripts/Show-MakeHelp.awk $(MAKEFILE_LIST)

help-full: ## Show the manual: every target and every variable (man page)
	man ./docs/devlore-cli.1

print-%: ## Print a variable's value, for a script (make -s print-GOLANGCI_LINT_VERSION)
	echo '$($*)'

##@ Build

all: build ## Build everything (alias: build)

star: build/star ## Build the star code generator

# Run this only after `make check` passes. To go back to this tree's own star, delete build/star.lkg.
star-lkg: build/star ## Save build/star as the last known good star, which generates code from then on
	cp build/star build/star.lkg

# The one rule that builds star, so that no two builds of it meet under -j. star is built from the inventory, which
# `generate` scans again in a make of its own, once star has generated the code: one make runs a target once. Go's build
# cache makes this cheap when nothing changed.
build/star: inventory
	$(HOST_GO) build $(LDFLAGS) -o build/star ./cmd/star

# Another star takes the place of this tree's own, but never without a word. Its rule has a name of its own, because
# make would split a path that has a space in it.
STAR_RULE := $(if $(filter-out $(abspath build/star),$(abspath $(STAR))),other-star,build/star)

other-star:
	echo "This make uses $(STAR), and not this tree's own star."

# One rule for each platform selected, products/<goos>/<goarch>.
PLATFORM_BUILDS := $(addprefix products/,$(call select,host))
.PHONY: $(PLATFORM_BUILDS)
$(PLATFORM_BUILDS): products/%: generate
	GOOS=$(*D) GOARCH=$(*F) CGO_ENABLED=0 go build $(LDFLAGS) -o build/$(*D)-$(*F)/ $(PRODUCTS:%=./cmd/%)

# The linker says nothing about an -X flag for a symbol that doesn't exist. So the last lines ask build/writ for its
# version and its channel: it runs on this machine, whatever PLATFORM says, and has the same flags as the products.
build: $(PLATFORM_BUILDS) ## Build every product for PLATFORM (default: this machine), the tools and the CLI reference
	$(HOST_GO) build $(LDFLAGS) -o build/ $(addprefix ./cmd/,$(TOOLS) $(HOST_COPIES))
	build/devlore-docs$(HOST_GOEXE) --output-dir=docs/cli --version=$(VERSION)
	$(call expect,the version of build/writ,$(VERSION),build/writ$(HOST_GOEXE) version --short --output value)
	$(if $(CHANNEL),$(call expect,the channel of build/writ,$(CHANNEL) $(or $(PRERELEASE),false),\
		build/writ$(HOST_GOEXE) version --output 'template={{.channel}} {{.prerelease}}'))

host-build:
	$(MAKE) build PLATFORM=host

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

# The race detector needs cgo, and not every platform has it. Without it the tests run uninstrumented, and say so.
RACE = $(shell CGO_ENABLED=1 go list -race errors >/dev/null 2>&1 && echo -race)
NO_RACE = $(if $(GITHUB_ACTIONS),::warning title=Race detector unavailable::)The race detector is unavailable on \
	$(shell go env GOOS)/$(shell go env GOARCH): the tests run uninstrumented.

test-race: generate ## Run tests with race detector (TAGS=all|integration|e2e|"", default: all)
	$(if $(RACE),,$(info $(NO_RACE)))
	CGO_ENABLED=$(if $(RACE),1,0) $(GO_TEST) -count=1 $(RACE) -timeout 120s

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

golangci-lint-pinned: ## Verify the pinned golangci-lint is the one on PATH
	$(call expect,the version of golangci-lint,$(GOLANGCI_LINT_VERSION:v%=%),golangci-lint version --short)

lint: golangci-lint-pinned | $(STAR_RULE) ## Run golangci-lint through star, as CI does
	"$(STAR)" lint go ./...

shell-lint: | $(STAR_RULE) ## Lint shell scripts through star, as CI does
	"$(STAR)" lint shell .

starlark-lint: | $(STAR_RULE) ## Lint star's own scripts through star, as CI does
	"$(STAR)" lint starlark .

# gocyclo can't name its version, but Go writes the module's into each program.
gocyclo-pinned: ## Verify the pinned gocyclo is the one on PATH
	$(call expect,the version of gocyclo,$(GOCYCLO_VERSION),\
		go version -m "$$(type -P gocyclo)" | awk '$$1 == "mod" { print $$3 }')

complexity: gocyclo-pinned ## Check cyclomatic complexity (max 20)
	gocyclo -over 20 -ignore '_test\.go$$' .

NO_BASE_LAYER = BASE_LAYER must name an up-to-date checkout of noblefactor-engprod, found '$(BASE_LAYER)'

powershell-lint: ## Lint every PowerShell script with the base layer's gate and analyzer version
	$(if $(PSSCRIPTANALYZER_VERSION),,$(error $(NO_BASE_LAYER)))
	pwsh -NoProfile -Command "Import-Module -Name PSScriptAnalyzer -RequiredVersion $(PSSCRIPTANALYZER_VERSION) \
		-ErrorAction Stop; & '$(BASE_LAYER)/.github/scripts/Test-PowerShell.ps1'"

# The checks prove this tree's own star, even when there is a saved one. A star that you name does the whole check.
quality-gate check check-all: export STAR := build/star

# Every check of CI's quality-gate job, which runs this target, as `check` does (#670). It is one job because the
# ruleset requires that one: a check in another couldn't stop a merge (#964).
quality-gate: ## Run every check of CI's quality gate
	# All the code, up to date or not, so that git shows what differs.
	$(MAKE) --always-make generate
	# One machine links every platform, because the code is pure Go.
	$(MAKE) build PLATFORM=all
	$(MAKE) committed-files
	$(MAKE) vet-all
	# star's own lint, as its users run it, then golangci-lint by itself, in case star reports it wrong.
	$(MAKE) lint shell-lint starlark-lint
	$(MAKE) lint-all
	$(MAKE) powershell-lint
	$(MAKE) complexity
	$(MAKE) test-release

# A generated file that git lacks is as wrong as one that differs, because a build on Windows uses the committed code.
# git diff says nothing about such a file, and an ignored one counts too.
committed-files:
	echo "Comparing what git holds with what the build wrote"
	go mod tidy -diff
	git --no-pager diff --exit-code -- '*.gen.go' '*.gen_test.go'
	$(call expect,generated files that git lacks,,\
		git ls-files --others -- 'cmd/*.gen.go' 'cmd/*.gen_test.go' 'pkg/*.gen.go' 'pkg/*.gen_test.go')
	./scripts/Test-GuideFrontmatter.sh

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
	$(MAKE) ci-only

ci-only:
	echo "check-all passed on $(HOST_GOOS)/$(HOST_GOARCH). CI alone runs:"
	printf '  test and scenario on %s\n' $(filter-out $(HOST_GOOS)/$(HOST_GOARCH),$(ALL_PLATFORMS))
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

# The build for this machine comes first, to prove that the stamps bind: only a program that runs here can show that.
dist-all: host-build ## Build distribution archives for PLATFORM (default: every supported platform)
	bash scripts/Build-Distribution.sh "$(VERSION)" "$(PRODUCTS)" "$(call select,all)" $(LDFLAGS)

checksums: ## Generate SHA-256 checksums for distribution archives
	cd dist
	# Only the archives: the file of an earlier run lies beside them.
	shopt -s extglob
	shasum -a 256 devlore-cli_$(VERSION)_*.@(tar.gz|zip) >devlore-cli_$(VERSION)_checksums.txt
	echo "Checksums written to dist/devlore-cli_$(VERSION)_checksums.txt"

dist-clean: ## Remove distribution archives
	rm -rf dist/

##@ Code generation

# Every folder with a provider.go, or with only a resource.go, as mem has. One with neither has lost its provider, if
# star generated a file in it, and star deletes that file. star can't generate the code of elevator, whose compensation
# takes no activation record.
FOLDERS := $(patsubst %/.,%,$(wildcard $(P)/*/. $(SP)/*/.))
DECLARED := $(foreach folder,$(FOLDERS),$(if $(wildcard $(folder)/provider.go $(folder)/resource.go),$(folder)))
LOOSE_FILES := $(foreach folder,$(filter-out $(DECLARED),$(FOLDERS)),$(wildcard $(folder)/*.gen.go \
	$(folder)/*.gen_test.go $(folder)/gen/*.gen.go $(folder)/gen/*.gen_test.go))

# Names the loose files that star generated. In the comments above a file's code, the first line of this form tells who
# generated it. gosource.Mark reads the same line for star.
define by_star
for file in $(LOOSE_FILES); do
	while IFS= read -r line && line=$${line%$$'\r'} && [[ "$$line" =~ ^[[:space:]]*(//.*)?$$ ]]; do
		[[ "$$line" == "// Code generated "*" DO NOT EDIT." ]] || continue
		[[ "$$line" != "// Code generated by go.render; DO NOT EDIT." ]] || echo "$$file"
		break
	done <"$$file"
done
endef
LOST := $(if $(LOOSE_FILES),$(patsubst %/gen,%,$(patsubst %/,%,$(dir $(shell $(by_star))))))
PROVIDERS := $(filter-out $(P)/elevator,$(sort $(DECLARED) $(LOST)))
NO_PROVIDERS := $(filter-out $(PROVIDERS),$(FOLDERS))

# star leaves an empty file when somebody stops it while it writes one. Go compiles no package that has such a file, and
# star is built from these packages. So make deletes the file first, and then star writes it if the provider needs it.
# On Windows, where star wouldn't, the inventory stops and names the file.
STAR_FILES := $(foreach folder,$(FOLDERS),$(wildcard $(folder)/action_names.gen.go $(folder)/gen/*.gen.go \
	$(folder)/gen/*.gen_test.go))
EMPTY_FILES := $(if $(filter windows,$(HOST_GOOS)),,$(shell for file in $(STAR_FILES); do \
	[[ -s "$$file" ]] || echo "$$file"; done))
.PHONY: $(EMPTY_FILES)
$(EMPTY_FILES):
	# It was empty when make started. Another target, or another program, can have filled it since then.
	if [[ -f $@ && ! -s $@ ]]; then
		rm $@
		echo "Deleted $@, because it was empty."
	fi

# What decides a provider's code: its Go files, those that star generates included, and its folders, whose time shows
# that a file is gone. star's own part is its generator, with goast, which reads the Go code for it, and the engine's
# rule for names. star as a whole isn't here, because it holds every provider: any edit would generate all the code
# again. If another part of star matters after all, the quality gate finds it, because it generates everything.
folders = $(1) $(foreach folder,$(wildcard $(1)/*/.),$(call folders,$(folder:/.=)))
GENERATOR := $(foreach folder,$(call folders,star/extensions/com.noblefactor.devlore.Actions),$(wildcard $(folder)/*)) \
	$(foreach folder,$(call folders,$(SP)/goast),$(filter-out %.gen.go %_test.go,$(wildcard $(folder)/*.go))) \
	pkg/op/helpers.go
inputs = $(foreach folder,$(call folders,$(1)),$(folder)/. $(wildcard $(folder)/*.gen_test.go) \
	$(filter-out %_test.go,$(wildcard $(folder)/*.go)))
GENERATED := $(PROVIDERS:%=build/generated/%)

# A provider's code also depends on the packages that it imports from this module, directly or through others: a type in
# one of them can decide which parameters a caller gives. star names the folders of those that it reads, and the
# provider's list in build/generated has the files that were in them. When one comes or goes, the code is generated
# again. The names of the actions have no say, because they are only constants.
-include $(GENERATED:=.mk)
sources = $(filter-out %_test.go %/action_names.gen.go,$(1))
recorded = $(call sources,$(or $(IMPORTED_$(1)),none))
imported = $(call sources,$(wildcard $(addsuffix *.go,$(sort $(dir $(call recorded,$(1)))))))
moved = $(strip $(filter-out $(call recorded,$(1)),$(call imported,$(1))) \
	$(filter-out $(call imported,$(1)),$(call recorded,$(1))))
.PHONY: $(foreach provider,$(PROVIDERS),$(if $(call moved,$(provider)),build/generated/$(provider)))

# star writes a provider's files, and then this makes its list and its record in build/generated. So a run that stops
# halfway leaves no record, and the next one generates that provider again. XDG_DATA_HOME names a folder that doesn't
# exist, which hides the commands installed for you: loading them can make each run take almost twice as long.
.SECONDEXPANSION:
$(GENERATED): build/generated/%: $$(call inputs,$$*) $$(call imported,$$*) $(GENERATOR) go.mod build/generated/star
	echo "Generating the code of $*"
	mkdir -p $(@D)
	rm -f $@ $@.folders
	XDG_DATA_HOME="$(CURDIR)/build/none" "$(STAR)" devlore actions generate $* --imports=$@.folders --silent
	{
		printf 'IMPORTED_$* :='
		while IFS= read -r folder; do
			printf ' %s' "$$folder"/*.go
		done <$@.folders
		echo
	} >$@.mk
	touch $@

# What generated the code: which star, and the names of its generator's files, because a file that is gone has no time.
# When either changes, all the code is generated again. This tree's own star goes by its name, because it changes with
# every edit. make compares the record here, and not in a recipe, so that a dry run knows it and writes nothing.
GENERATED_BY := $(if $(filter other-star,$(STAR_RULE)),$(shell cksum <"$(STAR)"),build/star) $(sort $(GENERATOR))
ifneq ($(GENERATED_BY),$(shell cat build/generated/star 2>/dev/null))
.PHONY: build/generated/star
endif
build/generated/star: | $(STAR_RULE)
	mkdir -p $(@D)
	echo '$(GENERATED_BY)' >$@

.PHONY: $(PROVIDERS)
$(PROVIDERS): %: build/generated/% ## pkg/op/provider/<name>, cmd/star/provider/<name>: Generate one provider's code
	echo "The code of $@ is up to date."

# make takes a folder that is there for a target that is done. So these say why there is nothing to generate, and a name
# with the slash that a shell completes means the same as one without.
SLASHED := $(addsuffix /,$(PROVIDERS) $(NO_PROVIDERS))
.PHONY: $(NO_PROVIDERS) $(SLASHED)
$(NO_PROVIDERS): $(EMPTY_FILES)
	echo "ERROR: star can't generate the code of $@: $(if $(filter $(P)/elevator,$@),its \
	compensation takes no activation record,it has no provider.go and no resource.go)." >&2
	exit 1

$(SLASHED): %/: %

inventory: $(EMPTY_FILES) ## Write the two inventories, which link every provider into the programs
	$(HOST_GO) run ./cmd/devlore-inventory pkg/op/inventory/inventory.gen.go $(MODULE) pkg/op
	$(HOST_GO) run ./cmd/devlore-inventory cmd/star/inventory/inventory.gen.go $(MODULE) cmd/star

# A build on Windows uses the committed code, because star isn't reliable there yet. The quality gate, on Linux, proves
# that the committed code is what star generates.
generate: $(if $(filter windows,$(HOST_GOOS)),committed-code,$(GENERATED)) ## Generate the code of what changed
	$(MAKE) inventory

committed-code:
	echo "On Windows, make generates only the inventory: the providers keep their committed code."
