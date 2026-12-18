---
title: "Update the CLI Triage and credentials workflows"
issue: https://github.com/NobleFactor/devlore-cli/issues/1248
status: active
created: 2026-12-15
updated: 2026-12-15
documents:
  - kind: Rollout plan
    url: https://github.com/NobleFactor/noblefactor-engprod/blob/d055fcf8b3a4002c5647639856ad509a3ae636bb/docs/plans/feature/688-workflow-deprecations.md
    text: "Workflow deprecations across five repositories"
---

# Update the CLI Triage and credentials workflows

- [x] Install the two workflows and credentials-check script from the [engprod template revision](https://github.com/NobleFactor/noblefactor-engprod/commit/d055fcf8b3a4002c5647639856ad509a3ae636bb). All three files and the existing credentials configuration match that revision byte for byte.
- [ ] Submit the rollout PR to `develop` and verify its CLI checks. Before merge, compare the three installed files and credentials configuration with the [published organization templates](https://github.com/NobleFactor/.github/issues/27).
- [ ] After merge, verify an ordinary issue opening or transfer minted the App token and placed the issue in Triage. Dispatch the credentials check on the default branch and verify it checked the repository’s effective `ISSUE_TRACKING_CLIENT_ID`. Record the PR, merge, run revisions, attempts and URLs on the [coordinating issue](https://github.com/NobleFactor/noblefactor-engprod/issues/688). Check every job’s full logs through cleanup and all pages of annotations for either deprecation warning.
