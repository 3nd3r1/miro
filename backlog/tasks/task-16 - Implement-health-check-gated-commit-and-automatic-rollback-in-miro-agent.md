---
id: TASK-16
title: Implement health-check-gated commit and automatic rollback in miro-agent
status: To Do
assignee: []
created_date: '2026-11-30T13:19:00Z'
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
- [ ] #1 Health verification runs per bundle after activation before committing last_applied_sequence, current_system, current_generation, and current_model_sha256
- [ ] #2 When activation or the local inference health check fails, miro-agent rolls back the NixOS system profile and activates the previous known-good system, then confirms the rolled-back inference server is healthy
- [ ] #3 A rolled-back bundle keeps last_applied_sequence at the last committed sequence, records a rolled_back rollout event with the failure reason (or rollback_failed if recovery fails), and emits a signed status bundle
- [ ] #4 Re-running miro-agent while the failed bundle remains in inbound/ does not re-attempt it in a flap loop, while a newer higher-sequence bundle still applies normally
- [ ] #5 Go unit tests cover health timeout/failure rollback, activation failure rollback, rollback health failure, and no-flap reruns, and make check and nix build .#miro-agent pass
<!-- AC:END -->
