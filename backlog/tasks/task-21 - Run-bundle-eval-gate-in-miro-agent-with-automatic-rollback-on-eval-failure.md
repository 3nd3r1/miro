---
id: TASK-21
title: Run bundle eval gate in miro-agent with automatic rollback on eval failure
status: Done
assignee:
  - '@agy'
created_date: '2026-11-30T14:22:00Z'
updated_date: '2026-11-30T14:28:00Z'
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
- [x] #1 miro-agent runs the bundle's eval suite against the local inference endpoint after health verification succeeds and before committing last_applied_sequence
- [x] #2 When the eval suite passes, miro-agent commits the generation, persists eval results in AgentState, and includes them in the signed status bundle
- [x] #3 When the eval suite fails or errors, miro-agent automatically rolls back to the previous known-good generation, confirms recovery health, keeps last_applied_sequence unchanged, records a rolled_back event with the eval failure reason and eval results, and avoids flap loops on rerun
- [x] #4 nix/modules/agent.nix exposes inference/eval flags cleanly, Go unit tests cover eval pass, eval failure rollback, and no-flap reruns, and make check and nix build .#miro-agent pass
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add LastEvalResult (*eval.Result) to AgentState and optional EvalPath to PendingRollout in cmd/miro-agent/state.go, and include EvalResult in persistAndReport.
2. Add InferenceURL (--inference-url), EvalTimeout (--eval-timeout), and injectable eval.Runner to miro-agent Config/Agent and expose inferenceUrl/evalTimeout options in nix/modules/agent.nix.
3. Run the bundle's eval suite in applyBundle (and during crash recovery when present) after waitForHealth succeeds and before committing; on pass persist eval results and commit, on failure or error persist eval results and automatically roll back via rollbackAfterFailure with no-flap tracking.
4. Add unit tests covering eval pass commit, eval failure rollback + no-flap rerun, and eval runner error rollback, then verify with make check and nix build --no-link .#miro-agent.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Wired deterministic eval gate execution into miro-agent after health verification and before committing (and during crash recovery when a bundle eval suite is present). Passing suites persist eval results in AgentState and signed status; failing or erroring suites persist eval results and automatically roll back to the previous known-good generation with no-flap tracking. Exposed inferenceUrl and evalTimeout options in nix/modules/agent.nix. Verified with unit tests, make check (0 lint issues), and nix build --no-link .#miro-agent.
<!-- SECTION:FINAL_SUMMARY:END -->
