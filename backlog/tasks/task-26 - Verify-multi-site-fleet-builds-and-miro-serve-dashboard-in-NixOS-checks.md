---
id: TASK-26
title: Verify multi-site fleet builds and miro serve dashboard in NixOS checks
status: To Do
assignee: []
created_date: '2026-12-01T10:56:00Z'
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
- [ ] #1 nix/tests/e2e.nix verifies miro serve running on the hub VM serves /healthz, /api/status, and HTML at / reflecting real site state (healthy version, eval result, rollback history, and cleared pending bundles)
- [ ] #2 All fleet nixosConfigurations (site-a, site-b, site-c) evaluate and build cleanly without pulling model weights into /nix/store
- [ ] #3 make check (golangci-lint + go test ./...) and nix flake check pass with zero issues
<!-- AC:END -->
