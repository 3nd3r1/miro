---
id: TASK-22
title: Verify eval gate pass and eval-failure rollback in e2e NixOS VM test
status: To Do
assignee: []
created_date: '2026-11-30T14:22:00Z'
labels: []
milestone: m-4
dependencies:
  - TASK-21
priority: high
type: feature
ordinal: 9000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Milestone 4 is proven when the air-gapped NixOS VM test runs real deterministic eval suites against local llama-cpp, commits a passing bundle, and rolls back a healthy-server bundle whose eval suite fails.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 nix/tests/e2e.nix exports signed seq=1 (v2) with evals/basic.json and verifies site-a passes the eval gate, commits v2, and returns passing eval results to the hub
- [ ] #2 nix/tests/e2e.nix exports a newer signed bundle targeting a healthy-server generation with evals/failing.json and verifies site-a fails the eval gate, automatically rolls back to v2, and continues serving /health and /v1/chat/completions
- [ ] #3 Re-triggering miro-agent.service does not re-activate the eval-failed bundle, and hub miro import-status and miro status display the rollback reason, eval results, and pending none
- [ ] #4 nix flake check and make check pass
<!-- AC:END -->
