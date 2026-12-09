---
id: TASK-30
title: Capture real e2e-demo dashboard screenshot and sample hub state
status: To Do
assignee: []
created_date: '2026-12-09T10:56:00Z'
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
- [ ] #1 A realistic hub state fixture exists at `examples/demo-state.json` reflecting the `e2e-demo` outcome: `site-a` In Sync on `qwen25-05b` with a rejected replay event and `site-b` Rolled Back to `smollm2-360m` after eval failure
- [ ] #2 Running `go run ./cmd/miro status --state examples/demo-state.json` and `go run ./cmd/miro serve --state examples/demo-state.json` succeeds and renders both sites cleanly
- [ ] #3 A crisp screenshot of the rendered `miro serve` dashboard is saved under `docs/assets/` and visually inspected for readability and layout
<!-- AC:END -->
