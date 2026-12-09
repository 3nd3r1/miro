---
id: TASK-33
title: Rewrite README around the air-gap problem, visuals, and fast quickstart
status: To Do
assignee: []
created_date: '2026-12-09T10:56:00Z'
labels:
  - marketing
  - docs
milestone: m-8
dependencies:
  - TASK-30
  - TASK-31
priority: high
type: docs
ordinal: 19000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The current README opens with mechanics instead of the air-gap LLM delivery problem, has no visual proof above the fold, and requires multi-minute NixOS VM builds to try anything. Rewriting it around the core thesis (continuous delivery for machines with `-nic none`), real visuals, a clear comparison against networked GitOps/Docker/Ansible, and a 2-minute no-VM dashboard preview makes the project legible in 30 seconds.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Top of `README.md` hooks on the concrete air-gap problem and embeds the terminal demo GIF and `miro serve` dashboard screenshot from `docs/assets/`
- [ ] #2 Includes a concise "Why this design" section contrasting directory-copy NixOS + eval-gated rollback against networked GitOps, container registries, and ad-hoc scripts without duplicating `docs/architecture.md`
- [ ] #3 Includes a no-VM quickstart using `examples/demo-state.json` and `make check` alongside the full `nix flake check` VM test commands
- [ ] #4 Prose is plain, direct, and honest about what is real vs simulated, with all referenced paths and commands verified
<!-- AC:END -->
