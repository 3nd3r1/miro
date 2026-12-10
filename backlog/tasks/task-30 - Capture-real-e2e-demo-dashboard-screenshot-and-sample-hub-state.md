---
id: TASK-30
title: Capture real e2e-demo dashboard screenshot and sample hub state
status: Done
assignee:
  - '@agy'
created_date: '2026-12-09T10:56:00Z'
updated_date: '2026-12-10T12:54:00Z'
labels:
  - marketing
  - demo
milestone: m-8
dependencies: []
priority: high
type: docs
ordinal: 17000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Visitors landing on the repo cannot see what miro actually produces without booting multi-VM NixOS tests. Capturing a real hub state snapshot and rendered screenshot from the e2e-demo scenario gives immediate visual proof of multi-site rollout, eval-gated rollback, and replay rejection, and lets anyone preview `miro serve` and `miro status` locally in seconds.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A realistic hub state fixture exists at `examples/demo-state.json` reflecting the `e2e-demo` outcome: `site-a` In Sync on `qwen25-05b` with a rejected replay event and `site-b` Rolled Back to `smollm2-360m` after eval failure
- [x] #2 Running `go run ./cmd/miro status --state examples/demo-state.json` and `go run ./cmd/miro serve --state examples/demo-state.json` succeeds and renders both sites cleanly
- [x] #3 A crisp screenshot of the rendered `miro serve` dashboard is saved under `docs/assets/` and visually inspected for readability and layout
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Create examples/demo-state.json reflecting the exact e2e-demo final state (site-a In Sync on qwen25-05b with rejected seq=1 replay; site-b Rolled Back to smollm2-360m after failing-gate eval failure).
2. Verify go run ./cmd/miro status --state examples/demo-state.json and go run ./cmd/miro serve --state examples/demo-state.json (and make check).
3. Capture a clean screenshot of the rendered miro serve dashboard to docs/assets/dashboard-demo.png and visually inspect it.
4. Finalize TASK-30 acceptance criteria and commit.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added examples/demo-state.json matching the e2e-demo final state (site-a In Sync on qwen25-05b with rejected seq=1 replay; site-b Rolled Back to smollm2-360m after failing-gate eval failure) and captured a visually inspected retina screenshot of miro serve at docs/assets/dashboard-demo.png. Verified with go run ./cmd/miro status, miro serve, and make check.
<!-- SECTION:FINAL_SUMMARY:END -->
