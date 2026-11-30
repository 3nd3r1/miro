---
id: TASK-20
title: Package eval suites in bundles and report eval results in status and hub CLI
status: Done
assignee:
  - '@agy'
created_date: '2026-11-30T14:22:00Z'
updated_date: '2026-11-30T14:26:00Z'
labels: []
milestone: m-4
dependencies:
  - TASK-19
priority: high
type: feature
ordinal: 7000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Eval suites must travel inside signed outbound bundles with checksum verification so partial copies or tampering are caught, and status bundles and the hub CLI must persist and display eval gate results.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 internal/bundle supports an optional checksummed eval suite file in Manifest and verifies its presence, size, and SHA-256 during Verify and VerifySigned (returning ErrIncomplete or ErrCorrupt on partial or tampered files)
- [x] #2 internal/status includes optional eval results in status.Bundle so sites report suite pass/fail counts and per-case outcomes
- [x] #3 miro export accepts --eval <path> to validate, copy, and checksum an eval suite into the signed bundle, and miro import-status / miro status persist and display eval results in text and --json output
- [x] #4 Go unit tests cover bundle eval verification, status serialization, hub export with --eval, and status display, and make check and nix build .#miro pass
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add EvalDir constant and optional EvalFile (*FileChecksum) to bundle.Manifest in internal/bundle/bundle.go, validate it in Manifest.Validate, and verify its presence, size, and SHA-256 in bundle.Verify.
2. Add optional EvalResult (*eval.Result) to status.Bundle in internal/status/status.go and ActualState in cmd/miro/state.go.
3. Add --eval flag to miro export (ExportOptions.EvalPath) in cmd/miro/main.go and cmd/miro/hub.go to validate the eval suite via eval.ReadSuite, copy it into eval/<basename>, record EvalSuite and EvalFile in manifest.json, and persist/display EvalResult in miro import-status and miro status text/JSON output.
4. Add unit tests across internal/bundle, internal/status, and cmd/miro, then verify with make check and nix build --no-link .#miro.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added optional checksummed eval_file to bundle.Manifest and verification in bundle.Verify (detecting missing/truncated as ErrIncomplete and tampered as ErrCorrupt), added EvalResult to status.Bundle and hub ActualState, added --eval flag to miro export, and updated miro status to display eval summaries while preserving full eval_result in --json. Verified with unit tests, make check (0 lint issues), and nix build --no-link .#miro.
<!-- SECTION:FINAL_SUMMARY:END -->
