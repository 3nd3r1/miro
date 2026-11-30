---
id: TASK-15
title: Persist pre-activation rollout state and crash recovery in miro-agent
status: Done
assignee:
  - '@agy'
created_date: '2026-11-30T13:19:00Z'
updated_date: '2026-11-30T13:35:00Z'
labels: []
milestone: m-3
dependencies: []
priority: high
type: feature
ordinal: 1000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Before switching NixOS generations, miro-agent must record the current known-good system path, generation, and model on disk so an interrupted activation, crash, or reboot mid-rollout does not lose the rollback target.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 AgentState persists a pending rollout record containing the previous known-good system path, generation, model SHA-256, and target bundle metadata before activation runs
- [x] #2 When no prior AgentState exists, the agent captures the active running system path (falling back to /run/current-system when the profile symlink is unavailable) before switching
- [x] #3 On startup with an unfinished pending rollout record, miro-agent recovers by checking health of the target generation and either committing or rolling back to the recorded previous system
- [x] #4 Go unit tests cover pending-rollout persistence and crash-recovery commit and rollback paths, and make check passes
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add PendingRollout struct and pending_rollout field to AgentState in cmd/miro-agent/state.go, plus optional CurrentSystemLink config (defaulting to /run/current-system).
2. Add active system inspection that reads the system profile symlink and falls back to /run/current-system when unavailable.
3. Persist PendingRollout (previous system, generation, model SHA-256, and target bundle metadata) to disk immediately before activateSystem runs, and clear it when the rollout commits.
4. On Reconcile startup, if AgentState.PendingRollout is set, run crash recovery: probe health of the target generation and either commit the pending rollout or roll back to the recorded previous system (checking recovery health and recording rolled_back / rollback_failed), then persist and emit a signed status bundle.
5. Add unit tests covering pending-rollout persistence before activation, /run/current-system fallback, and crash-recovery commit and rollback paths, then verify with make check.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added PendingRollout persistence in AgentState before system activation, active system capture with /run/current-system fallback when the profile symlink is unavailable, and startup crash recovery that probes target health and either commits or rolls back to the previous known-good system. Verified with new unit tests and make check (golangci-lint 0 issues, go test ./... passing).
<!-- SECTION:FINAL_SUMMARY:END -->
