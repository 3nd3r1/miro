---
id: TASK-34
title: Draft Show HN and technical launch post pack
status: To Do
assignee: []
created_date: '2026-12-09T10:56:00Z'
labels:
  - marketing
  - writing
milestone: m-8
dependencies:
  - TASK-30
  - TASK-31
priority: medium
type: docs
ordinal: 20000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Miro appeals most to systems, NixOS, and edge-AI engineers who care about real constraints rather than marketing copy. Turning the verified build story—QEMU `-nic none` sites, `switch-to-configuration` trying to kill the agent mid-rollback, and temperature-0 evals catching broken quantized upgrades—into a ready-to-publish engineering write-up and launch snippets prepares the project for organic distribution.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A long-form technical post (`docs/launch-post.md` or equivalent) tells the build story with concrete architecture, real air-gap gotchas, embedded visuals, and an honest real-vs-simulated section
- [ ] #2 Includes ready-to-post launch copy tailored for Show HN (title + first comment), NixOS Discourse/Reddit, and a short social thread grounded strictly in verified repo behavior
- [ ] #3 Prose is reviewed for plain human voice with zero hype or unverified claims
<!-- AC:END -->
