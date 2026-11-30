---
id: TASK-15
title: Persist pre-activation rollout state and crash recovery in miro-agent
status: To Do
assignee: []
created_date: '2026-11-30T13:19:00Z'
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
- [ ] #1 AgentState persists a pending rollout record containing the previous known-good system path, generation, model SHA-256, and target bundle metadata before activation runs
- [ ] #2 When no prior AgentState exists, the agent captures the active running system path (falling back to /run/current-system when the profile symlink is unavailable) before switching
- [ ] #3 On startup with an unfinished pending rollout record, miro-agent recovers by checking health of the target generation and either committing or rolling back to the recorded previous system
- [ ] #4 Go unit tests cover pending-rollout persistence and crash-recovery commit and rollback paths, and make check passes
<!-- AC:END -->
