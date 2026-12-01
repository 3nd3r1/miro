---
id: TASK-24
title: Track model and eval metadata in hub state for multi-site fleet status
status: To Do
assignee: []
created_date: '2026-12-01T10:56:00Z'
labels: []
milestone: m-5
dependencies: []
priority: high
type: feature
ordinal: 11000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Hub state currently records only raw model SHA-256 digests on desired and pending bundles, without the model display name or eval suite name. Managing a multi-site fleet in both miro status and the upcoming miro serve dashboard needs readable model/eval metadata and verified multi-site dispatch across distinct per-site keys.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 DesiredState and ExportedBundle record optional model_name and eval_suite fields (omitempty) populated during miro export while remaining backwards-compatible with existing state.json files
- [ ] #2 miro status displays multi-site desired vs actual state clearly across multiple sites including model info, last contact/import timestamp when present, eval summary, rollback outcome, and pending bundles
- [ ] #3 Unit tests cover a 3-site fleet with distinct per-site ed25519 keys via --site-keys-dir, mixed healthy/rolled-back/pending states, and backwards-compatible state loading
<!-- AC:END -->
