---
title: "Release workflow"
updated: 2026-12-25
---

# Release workflow

Every push to `develop`, `main` or a `release/*` branch makes a pre-release, and a `v*` tag makes a full release. GitHub Actions does the work. This page says what each workflow does, how to make a release, and how a build gets its version.

<a id="github-actions-workflows"></a>

## 1. GitHub Actions workflows

The workflows are in `.github/workflows/`:

| Workflow | File | What starts it | What it does |
| --- | --- | --- | --- |
| `CI` | `ci.yaml` | Pushes and pull requests to `develop`, `main`, `release/*` | The quality gate, the tests and the scenarios |
| `Installers` | `installers.yaml` | Pushes and pull requests to `develop`, `main`, `release/*` | Tests `install.sh` and `install.ps1` against this checkout's programs |
| `Knowledge Extract` | `knowledge-extract.yaml` | Pushes and pull requests to `develop`, `main`, `release/*` | Builds and validates the knowledge base. A push opens a pull request to devlore-registry |
| `Publish CLI Docs` | `docs-publish.yaml` | Pushes to `develop`, `main`, `release/*` | Generates the command-line reference, copies the guides, and opens a pull request to the website |
| `Release` | `release.yaml` | Pushes to `develop`, `main`, `release/*`, and tags `v*` | Builds the archives, creates the GitHub release, and copies both installers to the website |
| `LKG Tag` | `lkg-tag.yaml` | An administrator, with `workflow_dispatch` | Tags the merge commit of a pull request as last known good |

<a id="workflow-details"></a>

### 1.1 What each workflow does

**ci.yaml** has three jobs. The ruleset of `develop` requires the first one:

- `quality-gate` installs its tools, then runs `make quality-gate`, as `make check` does on your machine. That generates all code again and compares it with git, and builds every platform. It checks `go.mod`, the guides' frontmatter and the complexity of functions. It runs vet and lint for every system, and the lint of shell, Starlark and PowerShell scripts. It makes one release twice, to compare the bytes. Then the job reports code metrics.
- `test` runs `make test-race` on darwin-arm64, linux-amd64, linux-arm64, windows-amd64 and windows-arm64.
- `scenario` runs `make test-scenario` on those platforms and darwin-amd64.

**installers.yaml** tests the installers against the programs of the same commit. It builds a release from this checkout. Then it runs `scripts/Test-InstallScript.sh` on Linux and macOS, with MacPorts too, and `scripts/Test-InstallScript.ps1` on Windows, under Windows PowerShell 5.1 and PowerShell 7.

**knowledge-extract.yaml** builds `star` and the knowledge base, and validates the schemas of both the packages and the knowledge. On a pull request it reports what would change. On a push it opens a pull request to devlore-registry.

**docs-publish.yaml** generates the command-line reference with `cmd/devlore-docs`, and copies the guides of `docs/guides/`. It opens and merges a pull request to `devlore.noblefactor.com`, with content in `src/content/cli/` and `src/content/guides/`.

**release.yaml** makes the release:

1. It builds the archives and their checksums with `make dist`, under the version that [version numbering](#version-numbering) gives.
2. It creates the GitHub release: a pre-release for a branch, and a full release for a tag.
3. It copies `install.sh` and `install.ps1` to the website's `public/` through a pull request. A run on `develop` changes the website's `develop`. One on `main` or a tag changes its `main`, and one on a release branch changes the branch of the same name.

**lkg-tag.yaml** takes the number of a merged pull request, and tags its merge commit `<base branch>/lkg`, such as `develop/lkg`. It moves the tag when there is one. It refuses anyone but an administrator, and a pull request that isn't merged.

<a id="what-happens-on-push"></a>

### 1.2 What a push starts

| Event | `ci.yaml` | `installers.yaml` | `knowledge-extract.yaml` | `docs-publish.yaml` | `release.yaml` |
| --- | --- | --- | --- | --- | --- |
| Push to `develop` | Runs | Runs | Opens a registry pull request | Opens a docs pull request | Pre-release, and both installers |
| Push to `main` | Runs | Runs | Opens a registry pull request | Opens a docs pull request | Pre-release (RC), and both installers |
| Push to `release/*` | Runs | Runs | Opens a registry pull request | Opens a docs pull request | Pre-release (RC), and both installers |
| `v*` tag | — | — | — | — | Full release, and both installers |
| Pull request to any of the three | Runs | Runs | Reports changes | — | — |

<a id="branch-strategy"></a>

## 2. Branches

| Branch or tag | Purpose |
| --- | --- |
| `develop` | Active development |
| `release/*` | Release candidates |
| `main` | Production releases |
| `v*` tags | Version releases |

<a id="development-flow"></a>

### 2.1 From a change to a release

```text
feature/* ──> develop ──> release/X.Y ──> main ──> tag vX.Y.Z
                │              │            │          │
             preview        preview    production  production
```

<a id="creating-a-release"></a>

## 3. Making a release

<a id="1-stabilize-on-a-release-branch"></a>

### 3.1 Stabilize on a release branch

```bash
# From develop, create a release branch
git checkout develop
git pull origin develop
git checkout -b release/1.0

# Push to trigger preview deployment
git push -u origin release/1.0
```

The release branch deploys to a preview environment of its own, for testing.

<a id="2-test-the-release-candidate"></a>

### 3.2 Test the release candidate

1. Check the preview deployment at the Azure SWA preview URL.
2. Run manual tests against the release candidate.
3. Fix problems directly on the release branch.

<a id="3-merge-to-main"></a>

### 3.3 Merge to main

```bash
# Create PR from release/1.0 to main
gh pr create --base main --head release/1.0 --title "Release 1.0"

# After approval, merge
gh pr merge --squash
```

<a id="4-tag-the-release"></a>

### 3.4 Tag the release

```bash
git checkout main
git pull origin main
git tag -a v1.0.0 -m "Release v1.0.0"
git push origin v1.0.0
```

[What a push starts](#what-happens-on-push) says what the tag does.

<a id="5-clean-up"></a>

### 3.5 Clean up

```bash
# Delete the release branch
git branch -d release/1.0
git push origin --delete release/1.0

# Merge main back to develop
git checkout develop
git merge main
git push origin develop
```

<a id="automated-deployments"></a>

<a id="required-secrets"></a>

## 4. Secrets that the workflows need

| Secret | Scope | Used by | Purpose |
| --- | --- | --- | --- |
| `NOBLEFACTOR_AUTOMATION_APP_ID` | Organization | `docs-publish.yaml`, `knowledge-extract.yaml`, `release.yaml` | The NobleFactor automation GitHub App, whose token writes to the website and devlore-registry |
| `NOBLEFACTOR_AUTOMATION_APP_PRIVATE_KEY` | Organization | The same three | The app's private key, from which each run makes a short-lived token |
| `GITHUB_TOKEN` | Automatic | `release.yaml`, `lkg-tag.yaml` | GitHub provides it. It creates GitHub releases, and checks the role of whoever starts the LKG workflow |

No workflow uses a personal token. Each one that writes to another repository makes its own token from the app, for that repository and that run.

The website's side is in [DEPLOYMENT.md of devlore.noblefactor.com](https://github.com/NobleFactor/devlore.noblefactor.com/blob/develop/DEPLOYMENT.md).

<a id="release-artifacts"></a>

## 5. What a release holds

`release.yaml` runs `make dist`, and each release has what that makes:

| Platform | Architecture | Format |
| --- | --- | --- |
| Darwin (macOS) | amd64, arm64 | `.tar.gz` |
| Linux | amd64, arm64 | `.tar.gz` |
| Windows | amd64, arm64 | `.zip` |

It also has `devlore-cli_<version>_checksums.txt`, with a SHA-256 line for each archive. Both installers and `self upgrade` check an archive against it before they extract anything. Each archive holds `lore`, `star` and `writ`, and `star`'s extensions under `share/`.

Nothing builds packages for package managers. The repository keeps `.goreleaser.yaml` (Homebrew, `winget`, `.deb`, `.rpm`) and `packaging/macports/` (a template of a `Portfile`, and its generator), and nothing runs or checks them. Whoever adopts them first compares the version stamps in `.goreleaser.yaml` with `LDFLAGS` in the `Makefile`.

<a id="version-numbering"></a>

## 6. Version numbering

`release.yaml` gives each build its version, and the channel that its programs follow for `self upgrade`:

| Built from | Version | Release | Channel |
| --- | --- | --- | --- |
| `develop` | `v0.1.0-dev.<UTC stamp, YYYYMMDDhhmmss>` | Pre-release | `develop` |
| `main` | `v0.1.0-rc.<stamp>` | Pre-release | `release` |
| `release/X.Y` | `vX.Y-rc.<stamp>` | Pre-release | `release` |
| A `v*` tag | The tag, `vX.Y.Z` | Full release | `release` |

On your machine, `make dist` takes the version from git: the newest `v*` tag, and how far the checkout is from it. `DEVLORE_VERSION` gives another one, and a local build has no channel.

<a id="website-environments"></a>

## 7. Website environments

These are the environments as measured on 2026-10-21:

| Environment | URL | Pages | Installers |
| --- | --- | --- | --- |
| develop | `delightful-grass-0ac0a4c1e-develop.westus2.6.azurestaticapps.net` | Need a sign-in | Both need none, and are the ones of devlore-cli's `develop`. This is their published address, `INSTALLERS_URL` in `release.yaml` |
| `devlore.noblefactor.com` | `devlore.noblefactor.com` | Need a sign-in | An older `install.sh` needs none. `install.ps1` needs a sign-in ([#504](https://github.com/NobleFactor/devlore.noblefactor.com/issues/504)) |

<a id="local-testing"></a>

## 8. Trying an installer

The installers always download from GitHub Releases, and nothing changes where. To try a change to one before it merges, run it from the working tree into a scratch prefix. Put the XDG directories there too, so that no real registration changes:

```bash
scratch=$(mktemp -d)
XDG_CONFIG_HOME=$scratch/config XDG_DATA_HOME=$scratch/data \
  XDG_STATE_HOME=$scratch/state XDG_CACHE_HOME=$scratch/cache \
  bash install.sh --prefix="$scratch/prefix" --personal=<path>
```
