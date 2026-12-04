---
id: TASK-29
title: Write architecture doc with Mermaid diagrams and air-gap gotchas
status: Done
assignee:
  - '@agy'
created_date: '2026-12-04T14:48:00Z'
updated_date: '2026-12-04T14:49:00Z'
labels:
  - docs
milestone: m-7
dependencies: []
priority: medium
ordinal: 16000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
After removing PROJECT.md, the repo has no single technical reference for how the air-gapped hub, courier, and offline site agent fit together. Write docs/architecture.md documenting the implemented system, trust boundaries, agent state machine, and air-gap gotchas discovered in m-0 through m-6.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/architecture.md exists with Mermaid diagrams covering the end-to-end delivery loop and the site agent reconciliation/rollback flow
- [x] #2 docs/architecture.md documents bundle/status formats, signing and anti-replay rules, real air-gap gotchas from the implementation, and what is real vs simulated or not built yet
- [x] #3 README.md links to docs/architecture.md and all file paths referenced in the doc exist in the repo
<!-- AC:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added docs/architecture.md covering the air-gapped delivery loop and site agent state machine (with Mermaid diagrams), outbound/status bundle formats, Nix and ed25519 signing plus sequence anti-replay, real air-gap gotchas from m-0 through m-6, and what is real vs simulated or not built yet. Linked docs/architecture.md from README.md and AGENTS.md and verified all 17 referenced repo paths exist.
<!-- SECTION:FINAL_SUMMARY:END -->
