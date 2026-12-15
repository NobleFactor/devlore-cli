---
title: "Update the CLI Triage and credentials workflows"
issue: https://github.com/NobleFactor/devlore-cli/issues/1248
status: draft
created: 2026-12-15
updated: 2026-12-15
documents:
  - kind: Rollout plan
    url: https://github.com/NobleFactor/noblefactor-engprod/blob/d055fcf8b3a4002c5647639856ad509a3ae636bb/docs/plans/feature/688-workflow-deprecations.md
    text: "Workflow deprecations across five repositories"
---

# Update the CLI Triage and credentials workflows

- [ ] Prepare the two installed workflows and credentials-check script in parallel with the other rollout repositories. After [organization template publication](https://github.com/NobleFactor/.github/issues/27), compare all three files byte for byte with that merge. Compare the credentials configuration too. Run the CLI checks and submit one PR to `develop` for this issue.
- [ ] After merge, verify an ordinary issue opening or transfer minted the App token and placed the issue in Triage. Dispatch the credentials check on the default branch and verify it checked the repository’s effective `ISSUE_TRACKING_CLIENT_ID`. Record the PR, merge, run revisions, attempts and URLs on the [coordinating issue](https://github.com/NobleFactor/noblefactor-engprod/issues/688). Check every job’s full logs through cleanup and all pages of annotations for either deprecation warning.
