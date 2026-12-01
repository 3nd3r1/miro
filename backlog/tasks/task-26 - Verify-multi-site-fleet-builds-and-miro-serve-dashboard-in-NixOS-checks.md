---
id: TASK-26
title: Verify multi-site fleet builds and miro serve dashboard in NixOS checks
status: Done
assignee:
  - '@agy'
created_date: '2026-12-01T10:56:00Z'
updated_date: '2026-12-01T11:16:00Z'
labels: []
milestone: m-5
dependencies:
  - TASK-23
  - TASK-25
priority: high
type: feature
ordinal: 13000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Before closing m-5 and starting the full multi-VM demo E2E test in m-6, we need end-to-end verification that the Nix-packaged miro serve binary renders real hub state inside the NixOS VM test and that all fleet site configurations build and pass checks cleanly.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 nix/tests/e2e.nix verifies miro serve running on the hub VM serves /healthz, /api/status, and HTML at / reflecting real site state (healthy version, eval result, rollback history, and cleared pending bundles)
- [x] #2 All fleet nixosConfigurations (site-a, site-b, site-c) evaluate and build cleanly without pulling model weights into /nix/store
- [x] #3 make check (golangci-lint + go test ./...) and nix flake check pass with zero issues
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add pkgs.curl to the hub node in nix/tests/e2e.nix.
2. Start miro serve via systemd-run on the hub VM and verify /healthz, live HTML dashboard rendering at / after step 7 (In Sync, healthy, basic-smoke passed) and after step 19 (Rolled Back, failing-gate eval failure, rollback history, rejection events, no pending bundles), plus /api/status JSON parity.
3. Verify nix build of site-a, site-b, and site-c closures with zero .gguf store references.
4. Run make check (golangci-lint + go test -cover ./...) and full nix flake check --print-build-logs.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Verified make check (golangci-lint 0 issues, Go unit tests 74.6%-86.9% coverage), nix build of site-a/site-b/site-c with zero .gguf store references, and nix flake check (site-a-smoke and e2e-loop passing in 247.82s including live-reloading miro serve dashboard, /healthz, /api/status, and clean SIGTERM shutdown).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Extended nix/tests/e2e.nix to run miro serve on the hub VM via systemd-run, verifying /healthz, live-reloading server-rendered HTML at / across both In Sync and Rolled Back transitions, /api/status JSON parity with miro status --json, and graceful stop. Verified site-a/site-b/site-c builds without model store references, make check, and full nix flake check.
<!-- SECTION:FINAL_SUMMARY:END -->
