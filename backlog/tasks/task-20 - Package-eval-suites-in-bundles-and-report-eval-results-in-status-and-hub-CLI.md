---
id: TASK-20
title: Package eval suites in bundles and report eval results in status and hub CLI
status: To Do
assignee: []
created_date: '2026-11-30T14:22:00Z'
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
- [ ] #1 internal/bundle supports an optional checksummed eval suite file in Manifest and verifies its presence, size, and SHA-256 during Verify and VerifySigned (returning ErrIncomplete or ErrCorrupt on partial or tampered files)
- [ ] #2 internal/status includes optional eval results in status.Bundle so sites report suite pass/fail counts and per-case outcomes
- [ ] #3 miro export accepts --eval <path> to validate, copy, and checksum an eval suite into the signed bundle, and miro import-status / miro status persist and display eval results in text and --json output
- [ ] #4 Go unit tests cover bundle eval verification, status serialization, hub export with --eval, and status display, and make check and nix build .#miro pass
<!-- AC:END -->
