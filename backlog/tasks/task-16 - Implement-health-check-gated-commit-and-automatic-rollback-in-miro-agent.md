---
id: TASK-16
title: Implement health-check-gated commit and automatic rollback in miro-agent
status: Done
assignee:
  - '@agy'
created_date: '2026-11-30T13:19:00Z'
updated_date: '2026-11-30T13:37:00Z'
labels: []
milestone: m-3
dependencies:
  - TASK-15
priority: high
type: feature
ordinal: 2000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Currently miro-agent commits a bundle immediately after switch-to-configuration and only reports unhealthy status if inference fails to come up. On an air-gapped site, a broken generation or model update must automatically roll back to the previous generation, verify recovery health, report the failure reason, and avoid retrying the broken bundle in a loop.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Health verification runs per bundle after activation before committing last_applied_sequence, current_system, current_generation, and current_model_sha256
- [x] #2 When activation or the local inference health check fails, miro-agent rolls back the NixOS system profile and activates the previous known-good system, then confirms the rolled-back inference server is healthy
- [x] #3 A rolled-back bundle keeps last_applied_sequence at the last committed sequence, records a rolled_back rollout event with the failure reason (or rollback_failed if recovery fails), and emits a signed status bundle
- [x] #4 Re-running miro-agent while the failed bundle remains in inbound/ does not re-attempt it in a flap loop, while a newer higher-sequence bundle still applies normally
- [x] #5 Go unit tests cover health timeout/failure rollback, activation failure rollback, rollback health failure, and no-flap reruns, and make check and nix build .#miro-agent pass
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Gate bundle commit on per-bundle waitForHealth after activateSystem in applyBundle, before committing last_applied_sequence, current_system, current_generation, and current_model_sha256.
2. On activateSystem error or health-check failure, automatically call rollbackPendingRollout to restore the previous known-good system profile and generation, verify recovery health, record rolled_back or rollback_failed, and avoid re-running waitForHealth redundantly in Reconcile.
3. Keep rolled-back bundles tracked in AgentState.FailedBundles so reruns with the failed bundle still in inbound/ do not flap, while higher-sequence bundles apply normally.
4. Add unit tests covering health timeout/failure rollback, activation failure rollback, rollback health failure, and no-flap reruns plus newer bundle recovery.
5. Verify with make check and nix build .#miro-agent.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Gated bundle commit on per-bundle health verification after activation. Activation or health-check failures automatically roll back the NixOS system profile and generation to the recorded previous known-good system, verify recovery health, keep last_applied_sequence unchanged, record rolled_back or rollback_failed events with reasons, emit signed status, and track failed bundles in AgentState.FailedBundles to prevent flap loops while allowing higher-sequence bundles to apply. Verified with unit tests, make check (0 lint issues), and nix build --no-link .#miro-agent.
<!-- SECTION:FINAL_SUMMARY:END -->
