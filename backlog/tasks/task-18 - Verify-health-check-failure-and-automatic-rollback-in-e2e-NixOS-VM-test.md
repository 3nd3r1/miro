---
id: TASK-18
title: Verify health-check failure and automatic rollback in e2e NixOS VM test
status: To Do
assignee: []
created_date: '2026-11-30T13:19:00Z'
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
- [ ] #1 nix/tests/e2e.nix adds a broken v3 site-a generation whose local llama-cpp health check fails within the agent health timeout
- [ ] #2 After site-a is healthy on v2 (seq=1), hub exports signed seq=2 targeting broken v3, courier delivers it, and site-a automatically rolls back to v2 and serves /health and /v1/chat/completions again
- [ ] #3 Re-triggering miro-agent.service does not re-activate broken v3, and the signed status bundle returned to hub records last_applied_sequence=1, current_system=v2, health=healthy, and a rolled_back event with reason
- [ ] #4 miro import-status ingests the rollback report and miro status displays desired seq=2, actual seq=1 healthy, pending none, and the rollback reason; nix flake check and make check pass
<!-- AC:END -->
