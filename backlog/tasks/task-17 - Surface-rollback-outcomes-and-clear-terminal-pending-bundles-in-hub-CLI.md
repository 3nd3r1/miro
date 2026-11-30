---
id: TASK-17
title: Surface rollback outcomes and clear terminal pending bundles in hub CLI
status: To Do
assignee: []
created_date: '2026-11-30T13:19:00Z'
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
- [ ] #1 miro import-status clears exported bundles from pending_bundles when the verified status report contains a terminal rollout event (rolled_back, failed, or rejected) for that sequence, as well as when sequence <= last_applied_sequence
- [ ] #2 miro status text output shows the latest rollout outcome and reason when a site has rolled back or failed a delivery, while preserving full rollout_events in --json output
- [ ] #3 Go unit tests cover importing rolled-back status bundles, pending bundle clearing, and miro status text/JSON formatting, and make check and nix build .#miro pass
<!-- AC:END -->
