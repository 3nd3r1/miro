---
id: TASK-31
title: Record terminal demo GIF of the air-gapped rollout and rollback loop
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
ordinal: 18000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A courier-driven delivery loop is abstract in prose but obvious when watched for 30 seconds. A scripted, reproducible terminal recording showing signed bundle export, offline apply, an eval-triggered rollback, and signed status import lets strangers understand miro without installing Nix or booting VMs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A reproducible demo script or VHS tape is checked into the repo to regenerate the recording cleanly
- [ ] #2 The recorded walkthrough runs in under 45 seconds and clearly shows signed export, offline site reconcile, eval failure rollback, status import, and `miro status` output
- [ ] #3 The rendered GIF or animated SVG is saved under `docs/assets/` and visually inspected for font clarity, pacing, and zero broken frames
<!-- AC:END -->
