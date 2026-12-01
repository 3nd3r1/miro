---
id: TASK-25
title: Implement miro serve server-rendered HTML fleet dashboard
status: To Do
assignee: []
created_date: '2026-12-01T10:56:00Z'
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
- [ ] #1 miro serve [--state <path>] [--listen <addr>] serves a self-contained server-rendered HTML dashboard at GET / using Go html/template with zero external dependencies or external CDN assets
- [ ] #2 Dashboard reloads hub state from disk on each request and shows each site sorted by ID with desired version, actual version, sync/drift status, last contact (sequence and import time), health, eval results, rollout history (applied, failed eval, rolled back, rejected), pending bundles, and agent log tail when present
- [ ] #3 GET /api/status returns JSON HubState and GET /healthz returns 200 OK; server shuts down cleanly on context cancellation/signals
- [ ] #4 Unit tests with httptest cover empty state, multi-site mixed fleet (healthy upgraded, rolled-back eval failure, pending/uncontacted), HTML escaping, live state reload, corrupt state handling, /api/status, and /healthz
<!-- AC:END -->
