---
id: TASK-22
title: Verify eval gate pass and eval-failure rollback in e2e NixOS VM test
status: Done
assignee:
  - '@agy'
created_date: '2026-11-30T14:22:00Z'
updated_date: '2026-11-30T14:40:00Z'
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
- [x] #1 nix/tests/e2e.nix exports signed seq=1 (v2) with evals/basic.json and verifies site-a passes the eval gate, commits v2, and returns passing eval results to the hub
- [x] #2 nix/tests/e2e.nix exports a newer signed bundle targeting a healthy-server generation with evals/failing.json and verifies site-a fails the eval gate, automatically rolls back to v2, and continues serving /health and /v1/chat/completions
- [x] #3 Re-triggering miro-agent.service does not re-activate the eval-failed bundle, and hub miro import-status and miro status display the rollback reason, eval results, and pending none
- [x] #4 nix flake check and make check pass
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Include ../../evals and a healthy-server site_a_v4_bad_eval node in nix/tests/e2e.nix.
2. Export signed seq=1 (site_a_v2) with --eval evals/basic.json and verify site-a passes the eval gate, commits v2, and reports passing eval results to hub.
3. After the existing rejection and health-check rollback checks, export signed seq=3 targeting site_a_v4_bad_eval with --eval evals/failing.json, deliver via courier, and verify site-a fails the eval gate, rolls back to v2, serves /health and /v1/chat/completions, and does not flap on miro-agent.service rerun.
4. Return signed status to hub and verify miro import-status and miro status (text + JSON) display desired seq=3, actual seq=1 healthy on v2, failing eval summary, rolled_back eval reason, and pending none.
5. Verify with nix flake check and make check.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Extended nix/tests/e2e.nix with evals/basic.json on seq=1 (site_a_v2) and evals/failing.json on seq=3 (healthy-server site_a_v4_bad_eval), plus per-case eval failure logging in miro-agent. Verified passing eval gate commit, failing eval gate automatic rollback to healthy v2 serving /health and /v1/chat/completions, no-flap miro-agent.service rerun, and hub miro import-status / miro status showing eval summary, rollback reason, and pending none. Both nix flake check (site-a-smoke + e2e-loop in 217.18s) and make check passed.
<!-- SECTION:FINAL_SUMMARY:END -->
