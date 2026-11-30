---
id: TASK-17
title: Surface rollback outcomes and clear terminal pending bundles in hub CLI
status: Done
assignee:
  - '@agy'
created_date: '2026-11-30T13:19:00Z'
updated_date: '2026-11-30T13:38:00Z'
labels: []
milestone: m-3
dependencies: []
priority: high
type: feature
ordinal: 3000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
When an offline site rolls back a bundle, last_applied_sequence stays on the previous version while desired points at the newer exported sequence. The hub CLI needs to recognize terminal rollout outcomes for pending bundles and show operators why actual state lagged behind desired state.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 miro import-status clears exported bundles from pending_bundles when the verified status report contains a terminal rollout event (rolled_back, failed, or rejected) for that sequence, as well as when sequence <= last_applied_sequence
- [x] #2 miro status text output shows the latest rollout outcome and reason when a site has rolled back or failed a delivery, while preserving full rollout_events in --json output
- [x] #3 Go unit tests cover importing rolled-back status bundles, pending bundle clearing, and miro status text/JSON formatting, and make check and nix build .#miro pass
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Update filterPendingBundles in cmd/miro/hub.go to clear pending bundles whose sequence has a terminal rollout event (rolled_back, rollback_failed, failed, rejected) in addition to sequence <= last_applied_sequence.
2. Update writeSiteStatus in cmd/miro/hub.go to display the latest rollout outcome and reason when the latest rollout event is non-applied (e.g., rolled_back, rollback_failed, failed, rejected), while preserving full rollout_events in --json output.
3. Add Go unit tests in cmd/miro/hub_test.go covering importing rolled-back/failed/rejected status bundles, pending bundle clearing, and miro status text/JSON formatting.
4. Verify with make check and nix build .#miro.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Updated hub ImportStatus to clear pending bundles whose sequence has a terminal rollout event (rolled_back, rollback_failed, failed, rejected) in addition to sequence <= last_applied_sequence, and updated miro status text output to display the latest non-applied rollout outcome and reason while preserving full rollout_events in --json output. Verified with unit tests, make check (0 lint issues), and nix build --no-link .#miro.
<!-- SECTION:FINAL_SUMMARY:END -->
