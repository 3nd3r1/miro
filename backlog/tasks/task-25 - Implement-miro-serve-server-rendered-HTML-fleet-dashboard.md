---
id: TASK-25
title: Implement miro serve server-rendered HTML fleet dashboard
status: Done
assignee:
  - '@agy'
created_date: '2026-12-01T10:56:00Z'
updated_date: '2026-12-01T11:07:00Z'
labels: []
milestone: m-5
dependencies:
  - TASK-24
priority: high
type: feature
ordinal: 12000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Operators currently can only inspect fleet state via the miro status CLI. Milestone m-5 requires a server-rendered HTML dashboard (miro serve) built with the Go standard library so operators and E2E tests can view desired vs actual versions, last contact, health, eval results, rollout history, and pending bundles across all sites.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 miro serve [--state <path>] [--listen <addr>] serves a self-contained server-rendered HTML dashboard at GET / using Go html/template with zero external dependencies or external CDN assets
- [x] #2 Dashboard reloads hub state from disk on each request and shows each site sorted by ID with desired version, actual version, sync/drift status, last contact (sequence and import time), health, eval results, rollout history (applied, failed eval, rolled back, rejected), pending bundles, and agent log tail when present
- [x] #3 GET /api/status returns JSON HubState and GET /healthz returns 200 OK; server shuts down cleanly on context cancellation/signals
- [x] #4 Unit tests with httptest cover empty state, multi-site mixed fleet (healthy upgraded, rolled-back eval failure, pending/uncontacted), HTML escaping, live state reload, corrupt state handling, /api/status, and /healthz
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Create embedded HTML template cmd/miro/dashboard.html with self-contained CSS (zero external assets) rendering fleet summary and per-site cards (desired version, actual version, sync/drift badge, last contact sequence & timestamp, health, eval results + case details, rollout history newest-first, pending bundles, and collapsible agent log tail).
2. Implement cmd/miro/serve.go with NewDashboardHandler (GET /, GET /api/status, GET /healthz) reloading state.json on each request, plus Serve with signal/context graceful shutdown and listener startup.
3. Wire the serve subcommand (--state, --listen) into cmd/miro/main.go and update usage output.
4. Add comprehensive httptest unit tests in cmd/miro/serve_test.go covering empty state, multi-site mixed fleet, HTML escaping, live state reload, corrupt state handling, /api/status, /healthz, and Serve lifecycle.
5. Run make check and verify 0 lint issues and all tests pass.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Verified make check (golangci-lint 0 issues, cmd/miro 78.3% coverage with httptest suite) and nix build .#miro cleanly builds the static binary with embedded dashboard.html.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Implemented miro serve [--state <path>] [--listen <addr>] with embedded self-contained HTML template (cmd/miro/dashboard.html), live per-request hub state reload, fleet summary and sorted per-site cards (desired/actual versions, sync/drift badges, last contact, health, eval gate + case details, newest-first rollout history, pending bundles, and collapsible agent log tail), GET /api/status JSON, GET /healthz, graceful context/signal shutdown, and full httptest coverage.
<!-- SECTION:FINAL_SUMMARY:END -->
