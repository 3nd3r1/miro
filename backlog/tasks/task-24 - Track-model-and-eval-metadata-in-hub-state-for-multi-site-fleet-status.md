---
id: TASK-24
title: Track model and eval metadata in hub state for multi-site fleet status
status: Done
assignee:
  - '@agy'
created_date: '2026-12-01T10:56:00Z'
updated_date: '2026-12-01T11:04:00Z'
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
- [x] #1 DesiredState and ExportedBundle record optional model_name and eval_suite fields (omitempty) populated during miro export while remaining backwards-compatible with existing state.json files
- [x] #2 miro status displays multi-site desired vs actual state clearly across multiple sites including model info, last contact/import timestamp when present, eval summary, rollback outcome, and pending bundles
- [x] #3 Unit tests cover a 3-site fleet with distinct per-site ed25519 keys via --site-keys-dir, mixed healthy/rolled-back/pending states, and backwards-compatible state loading
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add optional omitempty model_name and eval_suite fields to DesiredState and ExportedBundle in cmd/miro/state.go, plus a deterministic site sync-state classifier shared by CLI and dashboard.
2. Populate model_name and eval_suite in Hub.Export/recordExport and enrich writeSiteStatus in cmd/miro/hub.go to show model name, eval suite, and last contact/import timestamp while keeping existing status output compatible.
3. Add unit tests in cmd/miro/hub_test.go covering a 3-site fleet (site-a, site-b, site-c) with distinct per-site ed25519 keys via --site-keys-dir, mixed healthy/rolled-back/pending states, and backwards-compatible loading of legacy state.json files.
4. Run make check and verify 0 lint issues and all unit tests pass.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Verified make check (golangci-lint 0 issues, all Go unit tests pass including 3-site fleet export/import/status, cross-site key rejection, legacy state.json loading, and SiteSyncStatus).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added optional omitempty model_name and eval_suite fields to DesiredState and ExportedBundle populated by Hub.Export, added a shared SiteSyncStatus classifier in cmd/miro/state.go, enriched miro status output with model names, eval suites, and last contact/import timestamps while maintaining full compatibility with existing tests, and added multi-site fleet and legacy-state unit tests.
<!-- SECTION:FINAL_SUMMARY:END -->
