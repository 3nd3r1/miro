---
id: TASK-21
title: Run bundle eval gate in miro-agent with automatic rollback on eval failure
status: To Do
assignee: []
created_date: '2026-11-30T14:22:00Z'
labels: []
milestone: m-4
dependencies:
  - TASK-19
  - TASK-20
priority: high
type: feature
ordinal: 8000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A generation whose inference server passes /health can still produce broken or wrong completions. miro-agent must run the bundle's eval suite against the local inference endpoint before committing, and roll back automatically when the eval gate fails.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 miro-agent runs the bundle's eval suite against the local inference endpoint after health verification succeeds and before committing last_applied_sequence
- [ ] #2 When the eval suite passes, miro-agent commits the generation, persists eval results in AgentState, and includes them in the signed status bundle
- [ ] #3 When the eval suite fails or errors, miro-agent automatically rolls back to the previous known-good generation, confirms recovery health, keeps last_applied_sequence unchanged, records a rolled_back event with the eval failure reason and eval results, and avoids flap loops on rerun
- [ ] #4 nix/modules/agent.nix exposes inference/eval flags cleanly, Go unit tests cover eval pass, eval failure rollback, and no-flap reruns, and make check and nix build .#miro-agent pass
<!-- AC:END -->
