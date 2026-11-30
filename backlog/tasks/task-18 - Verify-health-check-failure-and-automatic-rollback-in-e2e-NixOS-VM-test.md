---
id: TASK-18
title: Verify health-check failure and automatic rollback in e2e NixOS VM test
status: Done
assignee:
  - '@agy'
created_date: '2026-11-30T13:19:00Z'
updated_date: '2026-11-30T13:43:00Z'
labels: []
milestone: m-3
dependencies:
  - TASK-16
  - TASK-17
priority: high
type: feature
ordinal: 4000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Milestone 3 is only proven when the air-gapped NixOS VM test delivers a real signed generation whose inference server fails health checks and observes automatic rollback to the previous healthy generation, no-flap idempotency, and rollback reporting back on the hub.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 nix/tests/e2e.nix adds a broken v3 site-a generation whose local llama-cpp health check fails within the agent health timeout
- [x] #2 After site-a is healthy on v2 (seq=1), hub exports signed seq=2 targeting broken v3, courier delivers it, and site-a automatically rolls back to v2 and serves /health and /v1/chat/completions again
- [x] #3 Re-triggering miro-agent.service does not re-activate broken v3, and the signed status bundle returned to hub records last_applied_sequence=1, current_system=v2, health=healthy, and a rolled_back event with reason
- [x] #4 miro import-status ingests the rollback report and miro status displays desired seq=2, actual seq=1 healthy, pending none, and the rollback reason; nix flake check and make check pass
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add site_a_v3_broken node in nix/tests/e2e.nix with a missing modelSha256 so llama-cpp fails local health checks within the agent health timeout, and include its toplevel in hub additionalPaths (setting healthTimeout to 25s in siteABase for fast test runs).
2. Extend the e2e testScript: after site-a is healthy on v2 (seq=1), export signed seq=2 targeting site_a_v3_broken, deliver via courier, and assert automatic rollback to v2 with /health and /v1/chat/completions working again.
3. Re-trigger miro-agent.service with seq=2 still in inbound/ and assert no flap loop (still v2, same rollout_events count).
4. Return signed status to hub, run miro import-status and miro status (text + JSON), and assert desired seq=2, actual seq=1 healthy on v2, pending none, and the rolled_back reason.
5. Verify with nix flake check and make check.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added broken site_a_v3_broken generation to nix/tests/e2e.nix whose local llama-cpp health check fails within the agent health timeout. Verified end-to-end signed seq=2 delivery, automatic rollback to healthy v2 serving /health and /v1/chat/completions, no-flap miro-agent.service rerun, signed status return to hub, and miro status showing desired seq=2, actual seq=1 healthy, pending none, and rolled_back reason. Both nix flake check (site-a-smoke + e2e-loop) and make check passed.
<!-- SECTION:FINAL_SUMMARY:END -->
